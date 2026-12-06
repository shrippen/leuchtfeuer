#!/bin/sh
# Setzt ein Update in Kraft und kann es zurücknehmen (genutzt von install.sh, der Weboberfläche und vom Hook).
#
#   apply-update.sh apply <Stufe> [norestart] [nowatch]
#                                               Dateien aus <Stufe> (Verzeichnis, Pfade wie unter /data/leuchtfeuer) an
#                                               ihren Platz bringen. Vorher werden die ersetzten Dateien nach
#                                               /data/leuchtfeuer/.prev gesichert; <Stufe>/.remove listet Dateien, die
#                                               entfallen. Danach update-pending setzen: der Hook beobachtet die
#                                               Dienste 10 Minuten und nimmt das Update bei Ausfällen zurück
#                                               (nowatch: nicht, z. B. bei der Erstinstallation).
#   apply-update.sh rollback [Grund]            vorigen Stand aus .prev wiederherstellen, Dienste neu starten.
#
# podium.conf und ca-certificates.crt sind per Bind-Mount eingehängt: sie werden an Ort und Stelle überschrieben
# (gleiche Inode), sonst sähe der Mount die neue Datei nicht.
#
# Zielgerät (target.sh aus der Stufe, sonst $D/target.sh; optional, wie beim Hook) kann definieren:
#   target_update_note <apply|rollback>   merkt sich, ob die Hersteller-Software neu starten muss (bei apply: im
#                                         Verzeichnis der Stufe, vor dem Ersetzen)
#   target_update_restart                 startet die Hersteller-Software neu, wenn nötig (nach dem Neustart der Dienste)
set -e
D=${LEUCHTFEUER_DIR:-/data/leuchtfeuer}
R=${LEUCHTFEUER_RUN:-/run}
P=$D/.prev
log(){ echo "$(date '+%Y-%m-%d %H:%M:%S') update: $*" >> $D/hook.log; echo "$*"; }

target_update_note(){ :; }
target_update_restart(){ :; }
# shellcheck disable=SC1091
[ -f $D/target.sh ] && . $D/target.sh

inplace(){ case $1 in ./podium.conf|./ca-certificates.crt) return 0 ;; esac; return 1; }

restart_all(){
  # generic: Hook und Dienste laufen in der systemd-Unit (dieses Skript auch) - systemd startet alles neu
  if [ ! -f $D/boot.sh ] && command -v systemctl >/dev/null 2>&1 && systemctl is-active -q leuchtfeuer.service 2>/dev/null; then
    log "Neustart über systemd"; systemctl restart --no-block leuchtfeuer.service; return 0
  fi
  # Hook beenden, laufende Dienste beenden (sie werden vom neuen Hook gestartet), Hook neu starten
  pid=$(cat $R/leuchtfeuer-hook.pid 2>/dev/null); [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
  sleep 1
  for pf in $R/leuchtfeuer-svc-*.pid; do
    [ -f "$pf" ] || continue
    n=${pf#"$R"/leuchtfeuer-svc-}; n=${n%.pid}
    touch "$R/leuchtfeuer-svc-$n.expected"
    kill "$(cat "$pf")" 2>/dev/null || true
  done
  target_update_restart
  rm -f $R/leuchtfeuer-fw.rules $R/leuchtfeuer-svc-*.state
  sh $D/boot.sh init
}

# Zeilen aus .remove als ./Pfad. Erlaubt nur, was removablePath (update.go) erlaubt: Ersetzbares und alte Tidal-Dateien, nie
# Einstellungen oder Schlüssel. Übersprungen und protokolliert: alles andere, dazu .., ./, // und / am Anfang.
removelist(){
  while read -r f; do
    case $f in
      "") continue ;;
      /*|*..*|*./*|*//*) log "übersprungen (.remove): $f" >&2; continue ;;
      bin/*|lib/*|services/*|bluez/bin/*|bluez/lib/*|bluez/libexec/*|tidal/lib/*|tidal/dbus-system.conf) echo "./$f" ;;
      *) log "übersprungen (.remove): $f" >&2 ;;
    esac
  done < .remove
}

apply(){
  S=$1
  [ -d "$S" ] || { echo "Stufe $S fehlt" >&2; exit 1; }
  cd "$S"
  # Bringt das Paket eine target.sh, gelten deren Funktionen (die installierte kann älter sein); sie bleiben im
  # Speicher, auch für restart_all und einen späteren Rückfall
  # shellcheck disable=SC1091
  [ -f target.sh ] && . ./target.sh
  rm -rf "$P"; mkdir -p "$P"; : > "$P/.new-files"
  # Sicherung der Dateien, die ersetzt oder entfernt werden. Als Hardlink: die neue Datei kommt per mv, die alte
  # bleibt so ohne zweite Kopie erhalten (/data ist auf dem Invoke nur 123 MB groß). An Ort und Stelle
  # überschriebene Dateien (inplace) und Dateisysteme ohne Hardlinks: Kopie.
  RM=; [ -f .remove ] && RM=$(removelist)
  { find . -type f ! -name .remove ! -name VERSION; [ -n "$RM" ] && printf '%s\n' "$RM"; } | while read -r f; do
    if [ -f "$D/$f" ]; then
      mkdir -p "$P/$(dirname "$f")"
      if inplace "$f" || ! ln "$D/$f" "$P/$f" 2>/dev/null; then cp -p "$D/$f" "$P/$f"; fi
    else echo "$f" >> "$P/.new-files"; fi
  done
  cat $D/VERSION > "$P/VERSION" 2>/dev/null || true
  target_update_note apply
  find . -type f ! -name .remove | while read -r f; do
    if inplace "$f" && [ -f "$D/$f" ]; then cat "$f" > "$D/$f"; rm -f "$f"; continue; fi
    mkdir -p "$D/$(dirname "$f")"; mv -f "$f" "$D/$f"
  done
  [ -n "$RM" ] && printf '%s\n' "$RM" | while read -r f; do rm -f "$D/$f"; done
  cd $D; rm -rf "$S"
  chmod 600 $D/authorized_keys 2>/dev/null || true
  chmod 755 $D/*.sh $D/bin/* $D/services/*.sh 2>/dev/null || true
  [ "${WATCH:-1}" = 1 ] && date +%s > $D/update-pending
  rm -f $D/update-rolledback
  log "angewendet ($(cat $D/VERSION 2>/dev/null || echo '?'))"
}

rollback(){
  [ -d "$P" ] || { log "kein voriger Stand (.prev) vorhanden"; rm -f $D/update-pending; exit 1; }
  cd "$P"
  # Zurücklegen per mv: ersetzt den Verzeichniseintrag, statt in die Datei zu schreiben. Ein laufendes Programm ("Text
  # file busy") hält den Rückfall so nicht auf, und geladene Bibliotheken laufender Prozesse bleiben unberührt.
  # Liste vorher sammeln, damit find nicht durch einen Ordner läuft, aus dem gerade verschoben wird.
  list=$(find . -type f ! -name .new-files ! -name VERSION)
  printf '%s\n' "$list" | while read -r f; do
    [ -n "$f" ] || continue
    if inplace "$f" && [ -f "$D/$f" ]; then cat "$f" > "$D/$f"; else mkdir -p "$D/$(dirname "$f")"; mv -f "$f" "$D/$f"; fi
  done
  [ -f .new-files ] && while read -r f; do [ -n "$f" ] && rm -f "$D/$f"; done < .new-files
  [ -f VERSION ] && cp VERSION $D/VERSION
  cd $D; rm -rf "$P"
  rm -f $D/update-pending
  echo "$(date +%s) ${1:-}" > $D/update-rolledback
  target_update_note rollback
  # Rückfall auf eine Version vor der Umbenennung (Oktober 2026): deren Hook sucht das eigene dropbear unter dem alten
  # Namen - sonst hielte er SSH für tot und schaltete den Original-sshd und adbd ein
  if grep -q "invoke-dropbear.pid" $D/hook.sh 2>/dev/null && [ -f $R/leuchtfeuer-dropbear.pid ]; then
    cp $R/leuchtfeuer-dropbear.pid $R/invoke-dropbear.pid
  fi
  log "zurückgenommen (${1:-ohne Grund}), voriger Stand wiederhergestellt"
}

case ${1:-} in
  apply)
    WATCH=1; RESTART=1
    for o in "${3:-}" "${4:-}"; do case $o in nowatch) WATCH=0 ;; norestart) RESTART=0 ;; esac; done
    apply "${2:?Stufe fehlt}"; [ $RESTART = 0 ] || restart_all ;;
  rollback) rollback "${2:-}"; restart_all ;;
  *) sed -n '2,12p' "$0"; exit 2 ;;
esac
