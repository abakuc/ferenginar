#!/usr/bin/env bash
set -euo pipefail
out=$1
cache="$PWD/target/sources"
mkdir -p "$cache"
fetch() {
    local url=$1 sha=$2 file=$3
    if ! test -f "$file"; then
        local sources=("$url") candidate
        if [[ "$file" == *.tar.xz ]]; then
            sources=("https://pkg.hexops.org/zig/${file##*/}" "https://zig.linus.dev/zig/${file##*/}" "$url")
        fi
        for candidate in "${sources[@]}"; do
            if curl --proto '=https' -fsSL --connect-timeout 8 --max-time 75 --max-filesize 67108864 "$candidate" -o "$file.tmp.$$" &&
               echo "$sha  $file.tmp.$$" | sha256sum -c -; then
                mv "$file.tmp.$$" "$file"
                break
            fi
            rm -f "$file.tmp.$$"
        done
    fi
    echo "$sha  $file" | sha256sum -c -
}
case "$(uname -sm)" in
    "Linux x86_64") sha=1cbe9df9f27e6b78d14ccbca43b6703a404ef79ef1c463de901d7f088d4e2026 ;;
    "Linux aarch64") sha=9e8d11661d4ae3bd57702a3832781e23ad151dde5798e16a5ccd503f65234ff8 ;;
    *) echo 'The experimental terminal backend requires Linux x86_64 or aarch64.' >&2;exit 1 ;;
esac
tool=zig-$(uname -m)-linux-0.17.0
rev=8ef2587163accb0b2ecdd604cdc336cd8cd464a3
fetch "https://ziglang.org/download/0.17.0/$tool.tar.xz" "$sha" "$cache/$tool.tar.xz"
fetch "https://codeload.github.com/duanebester/gooey/tar.gz/$rev" 3c8a7e6ca154208110b6fd780597421b641b091f033abaf01c583671437ddcdd "$cache/$rev.tar.gz"
if ! test -f "$cache/$tool/ready"; then
    tmp=$(mktemp -d "$cache/build.XXXXXX")
    tar xf "$cache/$tool.tar.xz" -C "$tmp"
    touch "$tmp/$tool/ready"
    mv "$tmp/$tool" "$cache/"
    rmdir "$tmp"
fi
tar xf "$cache/$rev.tar.gz" -C "$out"
cp "$out/gooey-$rev/LICENSE" "$PWD/target/GOOEY-LICENSE"
"$cache/$tool/zig" build-lib -O ReleaseSafe -lc -fPIC -fcompiler-rt --dep gooey \
    -Mroot=layout.zig -Mgooey="$out/gooey-$rev/src/root.zig" -femit-bin="$out/libmarket_layout.a"
