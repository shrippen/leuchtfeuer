package main

import (
	"os"
	"reflect"
	"regexp"
	"testing"
)

// Die Liste in const.py (Home Assistant) muss der des Dienstes gleichen.
func TestSourceNamesInHA(t *testing.T) {
	b, err := os.ReadFile("../../custom_components/leuchtfeuer/const.py")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)SOURCES: Final = \[(.*?)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SOURCES in const.py nicht gefunden")
	}
	var got []string
	for _, x := range regexp.MustCompile(`"([a-z]+)"`).FindAllSubmatch(m[1], -1) {
		got = append(got, string(x[1]))
	}
	if !reflect.DeepEqual(got, allSourceNames) {
		t.Fatalf("const.py SOURCES: %v, erwartet %v", got, allSourceNames)
	}
}

// Jede Quelle braucht eine Beschriftung in app.js.
func TestSourceLabelsInWeb(t *testing.T) {
	b, err := os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const SRC = \{(.*?)\};`).FindSubmatch(b)
	if m == nil {
		t.Fatal("SRC in app.js nicht gefunden")
	}
	labels := map[string]bool{}
	for _, x := range regexp.MustCompile(`(?:^|[,{ ])([a-z]+):`).FindAllSubmatch(m[1], -1) {
		labels[string(x[1])] = true
	}
	for _, n := range allSourceNames {
		if !labels[n] {
			t.Errorf("app.js SRC ohne Beschriftung für %q", n)
		}
	}
}
