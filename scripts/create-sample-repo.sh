#!/usr/bin/env bash
# Create a sample privage repository in the named subdirectory of the
# current directory. The privage binary defaults to "privage" on PATH and
# can be overridden with the PRIVAGE_BIN environment variable.
#
# Usage: create-sample-repo.sh <directory-name>
#
# The repository holds 20 entries: 15 small files and 5 big files, one of
# them 150 MB.

set -euo pipefail

if [ "$#" -ne 1 ]; then
	echo "usage: $(basename "$0") <directory-name>" >&2
	exit 1
fi

privage_bin="${PRIVAGE_BIN:-privage}"
privage="$(command -v "$privage_bin")" || {
	echo "privage not found: $privage_bin" >&2
	exit 1
}
privage="$(realpath "$privage")"

sample_dir="$PWD/$1"
mkdir -p "$sample_dir"
cd "$sample_dir"

# Throwaway HOME so init does not touch the real configuration.
mkdir -p .home
HOME="$PWD/.home" "$privage" init
mv privage-key.txt sample-key.txt
rm -rf .home

for i in $(seq 1 15); do
	printf 'entry %d\n' "$i" > "small-$i.txt"
done

for i in 1 2 3 4; do
	truncate -s 20M "big-$i.bin"
done
truncate -s 150M big-5.bin

for file in small-*.txt big-*.bin; do
	"$privage" -r . -k sample-key.txt add test "$file"
done

"$privage" -r . -k sample-key.txt reencrypt --clean

printf 'Sample repository created in %s\n' "$PWD"
