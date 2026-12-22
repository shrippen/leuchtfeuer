#!/bin/sh
# Übersetzt leuchtfeuer-pipe.c und bindet es an libasound.so.2, ohne dass alsa-lib beim Bauen da sein muss (Attrappe mit
# denselben Namen). Die Bindung ist nötig: Programme, die alsa-lib erst zur Laufzeit laden (Sendspin), reichen deren
# Funktionen nicht an Plugins weiter.
#   build-pipe.sh <C-Compiler> <Ziel.so>
set -eu
src=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
for f in snd_pcm_ioplug_create snd_pcm_ioplug_delete snd_pcm_ioplug_set_param_minmax snd_pcm_ioplug_set_param_list \
  snd_config_iterator_first snd_config_iterator_next snd_config_iterator_end snd_config_iterator_entry snd_config_get_id \
  snd_config_get_string; do echo "void $f(void) {}"; done > "$tmp/asound.c"
"$1" -shared -fPIC -Wl,-soname,libasound.so.2 -o "$tmp/libasound.so" "$tmp/asound.c"
"$1" -shared -fPIC -O2 -Wall -Wextra -Werror -Wl,-z,defs -o "$2" "$src/leuchtfeuer-pipe.c" -L"$tmp" -lasound -lpthread
