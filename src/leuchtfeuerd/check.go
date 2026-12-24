package main

import (
	"strings"
	"unicode"
)

// isHTTPURL: Adresse beginnt mit http:// oder https:// (Streams, Dateien, Dienste) und steht in einer Zeile.
func isHTTPURL(u string) bool {
	return (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) && !strings.ContainsFunc(u, unicode.IsControl)
}
