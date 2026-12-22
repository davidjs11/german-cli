#!/bin/sh
# Installs Piper and a German voice (about 270 MB) for natural pronunciation.
# Everything goes into one folder; delete it to uninstall.
set -eu
dir="${XDG_DATA_HOME:-$HOME/.local/share}/german/voice"
voice="${1:-de_DE-thorsten-medium}"
mkdir -p "$dir"
python3 -m venv "$dir/venv"
"$dir/venv/bin/pip" install --quiet piper-tts
"$dir/venv/bin/python" -m piper.download_voices --data-dir "$dir" "$voice"
echo "Done. Press p or ctrl+p in the app to listen."
