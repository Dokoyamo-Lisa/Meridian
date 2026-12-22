#!/bin/sh
# Prints the licenses of the libraries that are part of Rosélune's programs and web pages, for a
# release's THIRD-PARTY.txt. Run from the repository, with web/node_modules installed.
#   GO=go sh deploy/third-party.sh > THIRD-PARTY.txt
set -eu
GO=${GO:-go}

part() { # name, license file
	printf '\n================================================================================\n%s\n\n' "$1"
	cat "$2"
	echo
}

echo "Rosélune contains the following work of others, each under its own license."

root=$($GO env GOROOT)
part "The Go standard library" "$root/LICENSE"

mods=$(for arch in amd64 arm64; do
	GOOS=linux GOARCH=$arch $GO list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/meridian ./cmd/meridian-agent
done | sort -u)
echo "$mods" | while IFS='|' read -r name dir; do
	[ -n "$name" ] || continue
	found=
	for f in "$dir"/LICENSE* "$dir"/license* "$dir"/COPYING* "$dir"/NOTICE*; do
		[ -f "$f" ] || continue
		part "$name" "$f"
		found=1
	done
	[ -n "$found" ] || { echo "no license file: $name" >&2; exit 1; }
done

for name in preact @xterm/xterm @xterm/addon-fit; do
	part "$name" "web/node_modules/$name/LICENSE"
done
part "qrcode-generator" deploy/licenses/qrcode-generator.txt
part "Monocraft (font)" web/public/licenses/Monocraft-OFL.txt
part "world-atlas (map outlines)" web/tools/world-atlas-LICENSE.txt
