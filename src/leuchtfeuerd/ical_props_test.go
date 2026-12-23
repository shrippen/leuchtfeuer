package main

import (
	"reflect"
	"testing"
	"time"
)

// Schreibweisen und kaputte Angaben eines Termins: was gelesen wird und was wegfällt.
func TestICSProperties(t *testing.T) {
	const data = `BEGIN:VCALENDAR
BEGIN:VEVENT
uid:a
summary:Eins\, zwei
status:tentative
dtstart;value=date:20261005
dtend;value=date:20261006
rrule:freq=daily;count=3;kaputt
exdate;value=date:20261006,unsinn,20261007
ohne Doppelpunkt
END:VEVENT
BEGIN:VEVENT
UID:b
DTSTART:20261005T100000Z
DTEND:unsinn
DURATION:PT30M
RECURRENCE-ID:20261004T100000Z
END:VEVENT
BEGIN:VEVENT
UID:ohne-anfang
DTSTART:unsinn
RECURRENCE-ID:unsinn
END:VEVENT
END:VCALENDAR
`
	day := func(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC) }
	hour := func(d int) time.Time { return day(d).Add(10 * time.Hour) }
	want := []icsEvent{
		{uid: "a", summary: "Eins, zwei", status: "TENTATIVE", start: day(5), end: day(6), allDay: true,
			rrule:   map[string]string{"FREQ": "DAILY", "COUNT": "3"},
			exdates: map[int64]bool{20261006: true, 20261007: true}},
		{uid: "b", start: hour(5), dur: 30 * time.Minute, exdates: map[int64]bool{}, recurID: hour(4), hasRecur: true},
	}

	got, err := parseICS(data, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Termine:\n%+v\nerwartet:\n%+v", got, want)
	}
}
