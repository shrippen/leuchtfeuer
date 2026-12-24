package main

import (
	"bytes"
	"log"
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
