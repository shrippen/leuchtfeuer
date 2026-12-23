module castrecv

go 1.26.0

toolchain go1.27.5

require (
	github.com/grandcat/zeroconf v1.0.0
	leuchtfeuer/lfbus v0.0.0
)

require (
	github.com/cenkalti/backoff v2.2.1+incompatible // indirect
	github.com/miekg/dns v1.1.73 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace leuchtfeuer/lfbus => ../lfbus
