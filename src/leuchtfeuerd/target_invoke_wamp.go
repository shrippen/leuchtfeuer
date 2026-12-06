package main

import "leuchtfeuer/wamp"

// Gemeinsamer WAMP-Client (src/wamp): kurze Namen für den Invoke-Teil (toInt auch in demo.go).
type hub = wamp.Hub

func newHub() *hub                  { return wamp.NewHub(wamp.Addr) }
func toInt(v any) int               { return wamp.ToInt(v) }
func toStrMap(v any) map[string]any { return wamp.ToStrMap(v) }
