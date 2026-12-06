package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const haDir = "../../custom_components/leuchtfeuer"

var (
	haConstList   = regexp.MustCompile(`(?s)ACTIONS: Final = \[(.*?)\]`)
	haQuoted      = regexp.MustCompile(`"(\w+)"`)
	haServiceList = regexp.MustCompile(`translation_key: action\n\s+options:\n((?:\s+- \w+\n)+)`)
	haListItem    = regexp.MustCompile(`- (\w+)`)
)

func readHA(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(haDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func submatches(re *regexp.Regexp, s string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

// haLabels liefert die Aktionsnamen, für die eine Übersetzungsdatei eine Beschriftung hat.
func haLabels(t *testing.T, name string) []string {
	t.Helper()
	var v struct {
		Selector struct {
			Action struct {
				Options map[string]string `json:"options"`
			} `json:"action"`
		} `json:"selector"`
	}
	if err := json.Unmarshal([]byte(readHA(t, name)), &v); err != nil {
		t.Fatal(err)
	}
	var out []string
	for k := range v.Selector.Action.Options {
		out = append(out, k)
	}
	return out
}

// Die Aktionsnamen des Dienstes und der Home-Assistant-Erweiterung müssen übereinstimmen,
// sonst lehnt Home Assistant eine Aktion ab oder zeigt sie nicht an.
func TestActionNamesMatchHA(t *testing.T) {
	c := haConstList.FindStringSubmatch(readHA(t, "const.py"))
	if c == nil {
		t.Fatal("ACTIONS in const.py nicht gefunden")
	}
	s := haServiceList.FindStringSubmatch(readHA(t, "services.yaml"))
	if s == nil {
		t.Fatal("Aktionsliste in services.yaml nicht gefunden")
	}
	lists := map[string][]string{
		"const.py":             submatches(haQuoted, c[1]),
		"services.yaml":        submatches(haListItem, s[1]),
		"strings.json":         haLabels(t, "strings.json"),
		"translations/en.json": haLabels(t, "translations/en.json"),
		"translations/de.json": haLabels(t, "translations/de.json"),
	}

	want := append([]string{}, actionNames...)
	sort.Strings(want)
	for file, got := range lists {
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: %v, Dienst (actionNames): %v", file, got, want)
		}
	}
}
