#!/usr/bin/env bash
# Only the requested terminal cut is cached. No credentials, source checkout or master required.
set -euo pipefail
ref=e69a81b50029ca1da0d5c9dfdbfd6379c8846644
case "$1" in
    dive) sha=837c48d83c2d151ae02777cb7b59076b3474f0800c423ca158527e42010d9c08 ;;
    terminal) sha=2145ea1cc8404008ec2e0f7b25f63c0badb4bcfecd50a95cd12a30ca578092ed ;;
    *) exit 2 ;;
esac
mkdir -p out
file="out/$1.mp4"
verify() { echo "$sha  $1" | sha256sum -c --quiet -; }
if [[ -e "$file" ]]; then
    verify "$file"
    exit
fi
tmp=$(mktemp out/.origin.XXXXXX)
trap 'rm -f "$tmp"' EXIT
curl --proto '=https' -fsSL --connect-timeout 4 --max-time 18 \
  "https://raw.githubusercontent.com/abakuc/design-system/$ref/media/origin/v1/$1.mp4" -o "$tmp"
verify "$tmp"
ln "$tmp" "$file"
