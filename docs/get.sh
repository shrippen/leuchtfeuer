#!/bin/sh
# Installs or updates Leuchtfeuer on Debian and Raspberry Pi OS: picks the package for this computer, checks its
# signature, installs the programs it needs and starts the package's setup.sh.
#   curl -fsSL https://shrippen.github.io/leuchtfeuer/get.sh | sudo sh
#   curl -fsSL https://shrippen.github.io/leuchtfeuer/get.sh | sudo sh -s -- --name Kitchen --card Headphones
# Without --name and --card it asks on the terminal. Everything else: setup.sh in /opt/leuchtfeuer, docs/INSTALL.md.
set -eu
REPO=https://github.com/shrippen/leuchtfeuer
DIR=/opt/leuchtfeuer
PUBKEY=dtQQVKO7sjNFsOkvv/4LPvCdDJ3xEcSXTEJZ/EIu6NE=   # docs/release-key.pub (tests/get_test.sh compares them)
ED25519_DER='\060\052\060\005\006\003\053\145\160\003\041\000'   # ASN.1 head of an Ed25519 public key (RFC 8410)
UNIT=/etc/systemd/system/leuchtfeuer.service
FRESH=/var/lib/leuchtfeuer-new-services   # services to switch off, kept until that is done
# receivers whose packages start a service of their own: <package>:<service>. It would hold the ports or the sound card.
OWN_SERVICES="shairport-sync:shairport-sync gmediarender:gmediarender snapclient:snapclient bluez-alsa-utils:bluealsa-aplay"

case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de*) DE=1 ;; *) DE=0 ;; esac
t(){ if [ $DE = 1 ]; then printf '%s\n' "$2"; else printf '%s\n' "$1"; fi; }
die(){ t "$1" "$2" >&2; exit 1; }

# package architecture; the kernel's (uname -m) misleads: a 32-bit Raspberry Pi OS runs a 64-bit kernel
arch(){
  case $(dpkg --print-architecture)/$(uname -m) in
    armhf/armv6l) die "This Raspberry Pi (ARMv6) is too old: model 2 or newer is needed." "Dieser Raspberry Pi (ARMv6) ist zu alt, nötig ist Modell 2 oder neuer." ;;
    armhf/*) echo armv7 ;;
    arm64/*) echo arm64 ;;
    amd64/*) echo amd64 ;;
    *) die "No package for this computer ($(dpkg --print-architecture))." "Für diesen Rechner gibt es kein Paket ($(dpkg --print-architecture))." ;;
  esac
}

# verify <package> <signature>: signed is "leuchtfeuer-release:" + SHA-256 of the package (src/relsign)
verify(){
  { printf "$ED25519_DER"; printf '%s' "$PUBKEY" | base64 -d; } > "$T/key.der"
  base64 -d < "$2" > "$T/sig.bin" 2>/dev/null || return 1
  printf 'leuchtfeuer-release:%s' "$(sha256sum "$1" | cut -d' ' -f1)" > "$T/signed"
  openssl pkeyutl -verify -pubin -keyform DER -inkey "$T/key.der" -rawin -in "$T/signed" -sigfile "$T/sig.bin" >/dev/null 2>&1
}

# ask <question en> <de> <default>: answer from the terminal (stdin is this script), without one the default
ask(){
  printf '%s [%s]: ' "$(t "$1" "$2")" "$3" > "$TTY"
  a=; IFS= read -r a < "$TTY" || true
  printf '%s\n' "${a:-$3}"
}

# cards: "<id> <name>" of every sound card that can play
cards(){
  [ -r "$ASOUND/cards" ] || return 0
  sed -n 's/^ *\([0-9]*\) \[\([A-Za-z0-9_]*\) *\]: *\(.*\)$/\1 \2 \3/p' "$ASOUND/cards" | while read -r n id name; do
    grep -q "^$(printf %02d "$n")-.*playback" "$ASOUND/pcm" 2>/dev/null && printf '%s %s\n' "$id" "$name"
  done || true
}

ask_card(){
  list=$(cards); n=$(printf '%s' "$list" | grep -c . || true)
  [ "$n" -gt 1 ] || { printf '%s\n' "${list%% *}"; return; }
  { t "Sound cards:" "Soundkarten:"; printf '%s\n' "$list" | sed 's/^/  /'; } > "$TTY"
  ask "Which one is the speaker connected to? (first word)" "An welcher hängt der Lautsprecher? (erstes Wort)" "${list%% *}"
}

# a card given by --card has to exist (id or number)
check_card(){
  list=$(cards)
  [ -n "$1" ] && [ -n "$list" ] || return 0
  case $1 in *[!0-9]*) printf '%s\n' "$list" | grep -q "^$1 " ;; *) grep -q "^ *$1 \[" "$ASOUND/cards" ;; esac && return 0
  die "No sound card $1. There are:
$list" "Keine Soundkarte $1. Vorhanden:
$list"
}

# apt install; keeps configuration files the user changed, and never reads this script from stdin
apt_install(){
  apt-get "$@" -y -qq -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold >/dev/null </dev/null
}

# finishes what a power cut interrupted; apt refuses to install anything until then
apt_repair(){
  dpkg --force-confdef --force-confold --configure -a >/dev/null </dev/null || true
  apt_install -f --no-remove install || true
}

# installed, not merely unpacked or removed with its settings kept
installed(){ [ "$(dpkg-query -W -f '${db:Status-Status}' "$1" 2>/dev/null)" = installed ]; }

# playback and receivers
install_programs(){
  # after a power cut the packages are there already: then only the first run's list says which are new
  if [ ! -f "$FRESH" ]; then
    fresh=
    for s in $OWN_SERVICES; do installed "${s%:*}" || fresh="$fresh ${s#*:}"; done
    mkdir -p "${FRESH%/*}"; echo "$fresh" > "$FRESH.new"; sync; mv "$FRESH.new" "$FRESH"; sync
  fi
  fresh=$(cat "$FRESH")
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt_repair
  ok=1
  # shellcheck disable=SC2046
  apt_install install alsa-utils avahi-daemon bluez gstreamer1.0-tools gstreamer1.0-plugins-good gstreamer1.0-plugins-bad \
    gstreamer1.0-alsa $(for s in $OWN_SERVICES; do echo "${s%:*}"; done) || ok=0
  for p in $fresh; do systemctl disable --now "$p" >/dev/null 2>&1 || true; done
  [ $ok = 0 ] || rm -f "$FRESH"
  [ $ok = 1 ] || die "Installing the programs failed, see above." "Die Programme ließen sich nicht installieren, siehe oben."
  for s in $OWN_SERVICES; do
    p=${s#*:}
    if systemctl is-active -q "$p" 2>/dev/null; then
      t "Note: $p already runs as a service of its own. Switch it off, or it gets in Leuchtfeuer's way: sudo systemctl disable --now $p" \
        "Hinweis: $p läuft schon als eigener Dienst. Abschalten, sonst kommt es Leuchtfeuer in die Quere: sudo systemctl disable --now $p"
    fi
  done
}

main(){
  NAME='' CARD=''
  while [ $# -gt 0 ]; do
    case $1 in
      --name) NAME=${2:?}; shift 2 ;;
      --card) CARD=${2:?}; shift 2 ;;
      *) die "unknown option: $1" "unbekannte Option: $1" ;;
    esac
  done
  [ "$(id -u)" = 0 ] || die "Please run as root (sudo)." "Bitte als root ausführen (sudo)."
  for c in dpkg apt-get systemctl; do command -v $c >/dev/null || die "$c is missing: this script needs Debian or Raspberry Pi OS." "$c fehlt: Dieses Skript braucht Debian oder Raspberry Pi OS."; done
  for c in curl openssl; do command -v $c >/dev/null || { apt-get update -qq; apt_repair; apt_install install curl openssl ca-certificates; break; }; done
  openssl pkeyutl -help 2>&1 | grep -q rawin || die "This system is too old: Debian 12 or Raspberry Pi OS 12 (bookworm) or newer is needed." \
    "Dieses System ist zu alt, nötig ist Debian 12 oder Raspberry Pi OS 12 (bookworm) oder neuer."
  check_card "$CARD"
  ARCH=$(arch)
  T=$(mktemp -d); trap 'rm -rf "$T"' EXIT

  # newest release: the address "latest" leads to ".../tag/v1.2.3"
  tag=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$REPO/releases/latest"); tag=${tag##*/}
  case $tag in v[0-9]*) ;; *) die "No release found." "Kein Release gefunden." ;; esac
  pkg=leuchtfeuer-$tag-generic-$ARCH.tar.gz
  t "Loading Leuchtfeuer $tag ($ARCH) ..." "Lade Leuchtfeuer $tag ($ARCH) ..."
  for f in "$pkg" "$pkg.sig"; do curl -fsSL -o "$T/$f" "$REPO/releases/download/$tag/$f"; done
  verify "$T/$pkg" "$T/$pkg.sig" || die "The signature of the package is wrong, nothing was installed." "Die Signatur des Pakets stimmt nicht, nichts wurde installiert."
  mkdir "$T/lf"; tar -xzf "$T/$pkg" -C "$T/lf"

  # an installation in another folder (setup.sh --dir) is updated there
  other=$(sed -n 's/^Environment=LEUCHTFEUER_DIR=//p' "$UNIT" 2>/dev/null || true)
  [ -z "$other" ] || DIR=$other

  # an update keeps the settings and asks nothing
  if [ ! -f "$DIR/config" ] && (: > "$TTY") 2>/dev/null; then
    [ -n "$NAME" ] || NAME=$(ask "Name of the speaker" "Name des Lautsprechers" Leuchtfeuer)
    [ -n "$CARD" ] || CARD=$(ask_card)
    check_card "$CARD"
  fi
  set -- --dir "$DIR"
  [ -z "$NAME" ] || set -- "$@" --name "$NAME"
  [ -z "$CARD" ] || set -- "$@" --card "$CARD"
  sh "$T/lf/setup.sh" --check "$@" || exit 2   # before anything is installed
  t "Installing the programs for playback and the receivers ..." "Installiere die Programme für Wiedergabe und Empfänger ..."
  install_programs
  sh "$T/lf/setup.sh" "$@"
}

TTY=/dev/tty ASOUND=/proc/asound
main "$@"   # last line: a download that broke off runs nothing
