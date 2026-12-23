package main

import (
	"errors"
	"fmt"
	"strings"
)

// Meldungen für Nutzer sind zweisprachig in einem Text: "Deutsch / Englisch". Die API liefert ihn im Feld "error",
// die Oberfläche (errMsg in web/core.js) zeigt den Teil ihrer Sprache. Darum steht langSep genau einmal darin.

const langSep = " / "

// biErr: eine Meldung in beiden Sprachen; causes hält Fehler-Argumente für errors.Is/As erreichbar.
type biErr struct {
	de, en string
	causes []error
}

func (e *biErr) Error() string   { return e.de + langSep + e.en }
func (e *biErr) Unwrap() []error { return e.causes }

// errText formatiert beide Sprachen mit denselben args (Fehler mit %v, nicht %w). Ein zweisprachiger Fehler als
// Argument gibt jeder Sprache ihren Teil: errText("Uhr: %v", "Clock: %v", err).
func errText(de, en string, args ...any) error {
	deArgs, enArgs := make([]any, len(args)), make([]any, len(args))
	var causes []error
	for i, arg := range args {
		switch v := arg.(type) {
		case error:
			causes = append(causes, v)
			deArgs[i], enArgs[i] = splitErr(v)
		case string:
			deArgs[i], enArgs[i] = oneLang(v), oneLang(v)
		default:
			deArgs[i], enArgs[i] = v, v
		}
	}
	return &biErr{de: fmt.Sprintf(de, deArgs...), en: fmt.Sprintf(en, enArgs...), causes: causes}
}

// relang ordnet einen Fehler neu, in den eine Bibliothek einen zweisprachigen eingepackt hat:
// "tls: de / en" wird "tls: de / tls: en". Andere Fehler bleiben, wie sie sind.
func relang(err error) error {
	var inner *biErr
	if !errors.As(err, &inner) || err == error(inner) {
		return err
	}
	de, en := splitErr(err)
	return &biErr{de: de, en: en, causes: []error{err}}
}

// peerErr stellt der Meldung eines anderen Lautsprechers in beiden Sprachen seinen Namen voran.
func peerErr(name, msg string) error {
	p := strings.Split(msg, langSep)
	if len(p) != 2 {
		return fmt.Errorf("%s: %s", name, msg)
	}
	name = oneLang(name)
	return &biErr{de: name + ": " + p[0], en: name + ": " + p[1]}
}

// joinErrs fasst mehrere Fehler je Sprache zusammen: "a; b / a; b".
func joinErrs(errs []error) error {
	var de, en []string
	for _, err := range errs {
		d, e := splitErr(err)
		de, en = append(de, d), append(en, e)
	}
	return &biErr{de: strings.Join(de, "; "), en: strings.Join(en, "; "), causes: errs}
}

// splitErr liefert den deutschen und den englischen Text eines Fehlers.
func splitErr(err error) (de, en string) {
	var inner *biErr
	if !errors.As(err, &inner) {
		s := oneLang(err.Error())
		return s, s
	}
	s := err.Error()
	return strings.ReplaceAll(s, inner.Error(), inner.de), strings.ReplaceAll(s, inner.Error(), inner.en)
}

// oneLang nimmt fremdem Text den Sprachtrenner.
func oneLang(s string) string { return strings.ReplaceAll(s, langSep, "/") }
