package main

import (
	"bytes"
	"io"
	"log"
	"net"
	"strings"
	"testing"
)

// Protokolle gehen in Fehlerberichte. Eine unbekannte Nachricht kann Zugangsdaten der App enthalten: nur ihre Art nennen.
func TestUnknownMessagesHidden(t *testing.T) {
	var out bytes.Buffer
	old := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(old) })

	for _, ns := range []string{nsReceiver, nsMedia, "urn:x-cast:fremd"} {
		(&conn{}).handle(&castMessage{Namespace: ns, Payload: []byte(`{"type":"QUEUE_X","customData":{"accessToken":"geheim"}}`)})
	}
	if s := out.String(); strings.Contains(s, "geheim") || strings.Count(s, "QUEUE_X") != 3 {
		t.Fatalf("Protokoll: %s", s)
	}
}

// Eine Adresse mit Zeilenumbruch bleibt in ihren Anführungszeichen: Sonst stünde der Rest ungekürzt im Diagnosepaket.
func TestLoadLogsOneLine(t *testing.T) {
	var out bytes.Buffer
	old, oldPlayer := log.Writer(), pl
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(old); pl = oldPlayer })
	t.Setenv("PATH", "") // nichts abspielen
	pl = newPlayer("", func() {})

	speaker, sender := net.Pipe()
	defer sender.Close()
	go io.Copy(io.Discard, sender) // die Antwort interessiert hier nicht
	(&conn{c: speaker}).handle(&castMessage{Namespace: nsMedia, Payload: []byte(`{"type":"LOAD","media":{"contentId":"http://a.example/x\n?key=1"}}`)})
	if s := out.String(); !strings.Contains(s, `LOAD "http://a.example/x\n?key=1"`) {
		t.Fatalf("Protokoll: %s", s)
	}
}
