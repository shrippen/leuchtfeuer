#!/bin/sh
# title: AirPlay 2 (nqptp)
# group: airplay
# process: nqptp
# ports: udp 319:320, tcp 7000
# requires: nqptp
# default: on
# uses:
# Uhrenabgleich für AirPlay 2 (Modul airplay2): nqptp hört auf 319/udp und 320/udp, was shairport-sync hört, steht in
# /dev/shm/nqptp. Braucht beide Ports für sich allein (kein ptp4l). 7000/tcp gehört dem AirPlay-2-Empfänger selbst.
D=${LEUCHTFEUER_DIR:-/opt/leuchtfeuer}; PATH=$D/bin:$PATH
exec nqptp
