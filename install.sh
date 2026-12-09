#!/bin/sh
# Install kvx: download the release archive for this platform, verify its
# SHA-256 against the release checksums, then install the binary.
#
#   curl -fsSL https://raw.githubusercontent.com/tuan-nguyenduc/kvx/main/install.sh | sh
#
# Environment:
#   KVX_VERSION   version to install (default: latest)
#   KVX_BIN_DIR   install directory (default: /usr/local/bin, or ~/.local/bin
#                 when that is not writable)
#   KVX_BASE_URL  where to fetch release assets from (default: GitHub
#                 releases); useful for a private mirror
set -eu

REPO=tuan-nguyenduc/kvx
VERSION=${KVX_VERSION:-latest}

die() {
	echo "install.sh: $*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || die "$1 is required"
}

need uname
need tar
if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL "$1" -o "$2"; }
	fetch_stdout() { curl -fsSL "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -qO "$2" "$1"; }
	fetch_stdout() { wget -qO- "$1"; }
else
	die "curl or wget is required"
fi

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "unsupported OS: $(uname -s). Download a binary from https://github.com/$REPO/releases" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) die "unsupported architecture: $(uname -m)" ;;
esac

if [ "$VERSION" = latest ]; then
	VERSION=$(fetch_stdout "https://api.github.com/repos/$REPO/releases/latest" |
		sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$VERSION" ] || die "could not determine the latest version"
fi
num=${VERSION#v}

archive="kvx_${num}_${os}_${arch}.tar.gz"
base=${KVX_BASE_URL:-"https://github.com/$REPO/releases/download/$VERSION"}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading kvx $VERSION ($os/$arch)…"
fetch "$base/$archive" "$tmp/$archive" || die "no release asset named $archive"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "could not download checksums.txt"

expected=$(grep " $archive\$" "$tmp/checksums.txt" | awk '{print $1}')
[ -n "$expected" ] || die "$archive is not listed in checksums.txt"

if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/$archive" | awk '{print $1}')
elif command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')
else
	die "sha256sum or shasum is required to verify the download"
fi

[ "$actual" = "$expected" ] || die "checksum mismatch for $archive
  expected $expected
  actual   $actual
Refusing to install."
echo "Checksum verified."

tar -xzf "$tmp/$archive" -C "$tmp" kvx || die "could not extract kvx from $archive"

if [ -n "${KVX_BIN_DIR:-}" ]; then
	bindir=$KVX_BIN_DIR
elif [ -w /usr/local/bin ] 2>/dev/null; then
	bindir=/usr/local/bin
else
	bindir=$HOME/.local/bin
fi
mkdir -p "$bindir"
install -m 0755 "$tmp/kvx" "$bindir/kvx" 2>/dev/null ||
	{ cp "$tmp/kvx" "$bindir/kvx" && chmod 0755 "$bindir/kvx"; } ||
	die "could not install to $bindir (set KVX_BIN_DIR to somewhere writable)"

echo "Installed $("$bindir/kvx" version) to $bindir/kvx"
case ":$PATH:" in
*":$bindir:"*)
	echo "Try: kvx --demo"
	;;
*)
	echo
	echo "$bindir is not on your PATH yet. Either run it directly:"
	echo "    $bindir/kvx --demo"
	echo "or add it to this shell and future ones:"
	echo "    export PATH=\"$bindir:\$PATH\""
	echo "    echo 'export PATH=\"$bindir:\$PATH\"' >> ~/.bashrc"
	;;
esac
