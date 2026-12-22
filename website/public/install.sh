#!/bin/sh
# Installs the latest release of boxray in /usr/local/bin, on Linux and macOS.
# Run it again to update. To remove boxray: sudo rm /usr/local/bin/boxray
set -eu

fail() {
	echo "boxray: $1" >&2
	exit 1
}

main() {
	os=$(uname -s | tr '[:upper:]' '[:lower:]')
	case "$os" in
	linux | darwin) ;;
	*) fail "there is no version for $os" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "there is no version for $(uname -m) processors" ;;
	esac

	file="boxray_${os}_$arch"
	url=https://github.com/ArthurTab/boxray/releases/latest/download
	dir=/usr/local/bin
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	cd "$tmp"

	echo "Downloading boxray for $os $arch..."
	curl -fsSL -o "$file" "$url/$file" || fail "cannot download $url/$file"
	curl -fsSL -o checksums.txt "$url/checksums.txt" || fail "cannot download $url/checksums.txt"
	grep " $file\$" checksums.txt >expected.txt || fail "$file is missing from checksums.txt"
	if command -v sha256sum >/dev/null; then
		sha256sum -c expected.txt >/dev/null || fail "the download is damaged, try again"
	else
		shasum -a 256 -c expected.txt >/dev/null || fail "the download is damaged, try again"
	fi

	sudo=
	if [ "$(id -u)" -ne 0 ] && [ ! -w "$dir" ]; then
		echo "Writing to $dir needs administrator rights."
		sudo=sudo
	fi
	$sudo mkdir -p "$dir"
	$sudo install -m 755 "$file" "$dir/boxray"
	echo "Installed. To start: boxray ui"
}

# Last, so that a download that was cut runs nothing.
main
