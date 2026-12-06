package main

import (
	"errors"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeVolumeRPC struct {
	call func(string, ...any) ([]any, error)
	get  func(string, map[string]any, ...any) ([]any, map[string]any, error)
}

func (f fakeVolumeRPC) Call(proc string, args ...any) ([]any, error) {
	return f.call(proc, args...)
}
func (f fakeVolumeRPC) CallKw(proc string, kw map[string]any, args ...any) ([]any, map[string]any, error) {
	return f.get(proc, kw, args...)
}
func musicSnapshot(volume int) map[string]any {
	return map[string]any{"music": map[string]any{"volume": volume, "mute": 0}}
}

func TestInvokeVolumeSetUsesNonMutatingRead(t *testing.T) {
	for _, tc := range []struct{ target, delta int }{{25, 0}, {70, 45}, {200, 75}, {-10, -25}} {
		t.Run(strconv.Itoa(tc.target), func(t *testing.T) {
			var reads, writes int
			v := &volumeCtl{h: fakeVolumeRPC{
				get: func(proc string, kw map[string]any, args ...any) ([]any, map[string]any, error) {
					reads++
					if proc != invokeWAMP.VolumeGet || kw != nil || len(args) != 0 {
						t.Fatalf("unexpected read %s %v %v", proc, kw, args)
					}
					return nil, musicSnapshot(25), nil
				},
				call: func(proc string, args ...any) ([]any, error) {
					writes++
					if proc != invokeWAMP.VolumeAdjust || !reflect.DeepEqual(args, []any{tc.delta}) || tc.delta == 0 {
						t.Fatalf("unexpected command %s %v", proc, args)
					}
					return []any{25 + tc.delta}, nil
				},
			}}
			if err := v.SetVolume(tc.target); err != nil {
				t.Fatal(err)
			}
			wantWrites := 1
			if tc.delta == 0 {
				wantWrites = 0
			}
			if reads != 1 || writes != wantWrites {
				t.Fatalf("reads=%d writes=%d", reads, writes)
			}
		})
	}
}

func TestInvokeVolumeReadFailureDoesNotWrite(t *testing.T) {
	wantErr := errors.New("disconnected")
	for _, tc := range []struct {
		name string
		data map[string]any
		err  error
	}{{"rpc", nil, wantErr}, {"missing", map[string]any{}, nil}, {"missing-value", map[string]any{"music": map[string]any{"mute": 0}}, nil}} {
		t.Run(tc.name, func(t *testing.T) {
			v := &volumeCtl{h: fakeVolumeRPC{
				get:  func(string, map[string]any, ...any) ([]any, map[string]any, error) { return nil, tc.data, tc.err },
				call: func(string, ...any) ([]any, error) { t.Fatal("write after failed read"); return nil, nil },
			}}
			if err := v.SetVolume(50); err == nil || tc.err != nil && !errors.Is(err, tc.err) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestInvokeVolumeLateRPCResultCannotUndoEvent(t *testing.T) {
	v := &volumeCtl{}
	var changes int
	v.OnChange(func() { changes++ })
	v.set(20, nil)
	v.h = fakeVolumeRPC{call: func(string, ...any) ([]any, error) {
		// A newer physical volume event arrives before the caller processes the
		// result of an earlier command. The old result must not become state.
		v.set(60, nil)
		return []any{30}, nil
	}}
	if err := v.Adjust(10); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := v.Get(); got != 60 || changes != 2 {
		t.Fatalf("late response replayed: volume=%d changes=%d", got, changes)
	}
	v.set(60, nil)
	if changes != 2 {
		t.Fatal("duplicate volume event published")
	}
	m := true
	v.set(-1, &m)
	v.set(-1, &m)
	if changes != 3 {
		t.Fatal("duplicate mute event published")
	}
}

func TestInvokeVolumeRefreshCannotUndoNativeEvent(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		v := &volumeCtl{}
		if duplicate {
			v.set(66, nil)
		}
		var changes atomic.Int32
		v.OnChange(func() { changes.Add(1) })
		query, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		v.h = fakeVolumeRPC{get: func(string, map[string]any, ...any) ([]any, map[string]any, error) {
			close(query)
			<-release
			return nil, musicSnapshot(25), nil
		}}
		go func() { v.refresh(); close(done) }()
		<-query
		v.set(66, nil)
		close(release)
		<-done
		wantChanges := int32(1)
		if duplicate {
			wantChanges = 0
		}
		if got, _, _ := v.Get(); got != 66 || changes.Load() != wantChanges {
			t.Fatalf("stale refresh replayed: duplicate=%v volume=%d changes=%d", duplicate, got, changes.Load())
		}
	}
}

func TestInvokeVolumeRefreshInitialState(t *testing.T) {
	v := &volumeCtl{h: fakeVolumeRPC{get: func(string, map[string]any, ...any) ([]any, map[string]any, error) {
		return nil, musicSnapshot(25), nil
	}}}
	changes := 0
	v.OnChange(func() { changes++ })
	v.refresh()
	v.refresh()
	if n, mute, known := v.Get(); n != 25 || mute || !known || changes != 1 {
		t.Fatalf("initial snapshot: %d %v %v changes=%d", n, mute, known, changes)
	}
}

func TestInvokeVolumeRefreshKeepsNewMuteAndInitializesVolume(t *testing.T) {
	v := &volumeCtl{}
	query, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	v.h = fakeVolumeRPC{get: func(string, map[string]any, ...any) ([]any, map[string]any, error) {
		close(query)
		<-release
		return nil, musicSnapshot(25), nil // snapshot mute=false is now stale
	}}
	go func() { v.refresh(); close(done) }()
	<-query
	mute := true
	v.set(-1, &mute)
	if _, _, known := v.Get(); known {
		t.Fatal("a mute event alone cannot establish the initial volume")
	}
	close(release)
	<-done
	if n, muted, known := v.Get(); n != 25 || !muted || !known {
		t.Fatalf("partial refresh: %d %v %v", n, muted, known)
	}
}

func TestInvokeVolumeLateMuteRPCResultCannotUndoEvent(t *testing.T) {
	for _, toggle := range []bool{false, true} {
		v := &volumeCtl{}
		v.set(20, nil)
		v.h = fakeVolumeRPC{call: func(string, ...any) ([]any, error) {
			mute := true
			v.set(-1, &mute)
			return []any{false}, nil
		}}
		var err error
		if toggle {
			err = v.ToggleMute()
		} else {
			err = v.SetMute(false)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, muted, _ := v.Get(); !muted {
			t.Fatalf("late mute result replayed: toggle=%v", toggle)
		}
	}
}

func TestInvokeVolumeRelativeCommandWaitsForAbsoluteTransaction(t *testing.T) {
	var mu sync.Mutex
	var deltas []int
	query, release, relative := make(chan struct{}), make(chan struct{}), make(chan struct{})
	v := &volumeCtl{h: fakeVolumeRPC{
		get: func(string, map[string]any, ...any) ([]any, map[string]any, error) {
			close(query)
			<-release
			return nil, musicSnapshot(10), nil
		},
		call: func(_ string, args ...any) ([]any, error) {
			delta := args[0].(int)
			mu.Lock()
			deltas = append(deltas, delta)
			mu.Unlock()
			if delta == 5 {
				close(relative)
			}
			return nil, nil
		},
	}}
	errs := make(chan error, 2)
	go func() { errs <- v.SetVolume(20) }()
	<-query
	go func() { errs <- v.Adjust(5) }()
	select {
	case <-relative:
		close(release)
		t.Fatal("relative adjustment interrupted the absolute read/modify/write transaction")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(deltas, []int{10, 5}) {
		t.Fatalf("adjustment order: %v", deltas)
	}
}

func TestInvokeVolumeCommandsSerializeReadModifyWrite(t *testing.T) {
	var mu sync.Mutex
	current, reads := 10, 0
	firstQuery, secondQuery, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	v := &volumeCtl{h: fakeVolumeRPC{
		get: func(string, map[string]any, ...any) ([]any, map[string]any, error) {
			mu.Lock()
			reads++
			n, snapshot := reads, current
			mu.Unlock()
			if n == 1 {
				close(firstQuery)
				<-release
			} else {
				close(secondQuery)
			}
			return nil, musicSnapshot(snapshot), nil
		},
		call: func(proc string, args ...any) ([]any, error) {
			mu.Lock()
			defer mu.Unlock()
			current += args[0].(int)
			return []any{current}, nil
		},
	}}
	errs := make(chan error, 2)
	go func() { errs <- v.SetVolume(20) }()
	<-firstQuery
	go func() { errs <- v.SetVolume(40) }()
	select {
	case <-secondQuery:
		close(release)
		t.Fatal("second absolute command read state before the first command finished")
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if current != 40 {
		t.Fatalf("stale read caused overshoot: %d", current)
	}
}
