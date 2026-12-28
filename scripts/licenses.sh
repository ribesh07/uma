#!/bin/sh
# prints the licenses of all libraries inside the release files
# usage: scripts/licenses.sh linux/amd64 windows/amd64 ...
set -eu
export LC_ALL=C

# systems use different libraries, so collect them for each one
list=$(
	for target in "$@"; do
		CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go list -deps \
			-f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}' . || exit 1
	done
)
list=$(printf '%s\n' "$list" | sed '/^$/d' | sort -u)

line="================================================================================"
echo "uma contains the libraries below. Each one has its own license."
echo "Made by \"make licenses\", do not edit."

# golang.org/x/sys comes from the Go team and has the same license text as Go.
# Not every system ships the LICENSE file of Go itself.
printf '\n%s\nGo standard library and runtime\nhttps://go.dev\n%s\n\n' "$line" "$line"
cat "$(go list -m -f '{{.Dir}}' golang.org/x/sys)/LICENSE"

printf '%s\n' "$list" | while read -r path version; do
	dir=$(go list -m -f '{{.Dir}}' "$path")
	files=$(find "$dir" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort)
	if [ -z "$files" ]; then
		echo "no license file found for $path" >&2
		exit 1
	fi
	printf '\n%s\n%s %s\nhttps://pkg.go.dev/%s\n%s\n' "$line" "$path" "$version" "$path" "$line"
	# module paths have no spaces, so the plain list is safe
	for file in $files; do
		echo
		tr -d '\r' <"$file"
	done
done
