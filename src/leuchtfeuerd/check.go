package main

import "strings"

// isHTTPURL: Adresse beginnt mit http:// oder https:// (Streams, Dateien, Dienste).
func isHTTPURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}
