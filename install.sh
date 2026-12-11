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

# resolve_latest reads the tag from the Location header of the redirect at
# /releases/latest, which is not rate limited.
resolve_latest() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSLI -o /dev/null -w '%{url_effective}' \
			"https://github.com/$REPO/releases/latest" 2>/dev/null | sed -n 's|.*/tag/||p'
	else
		wget -q --server-response --max-redirect=5 -O /dev/null \
			"https://github.com/$REPO/releases/latest" 2>&1 |
			sed -n 's|.*Location:.*/tag/\([^ ]*\).*|\1|p' | tail -n 1
	fi
}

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
	# Follow the /releases/latest redirect rather than calling the API: the
	# API allows only 60 unauthenticated requests an hour per IP, which a
	# jump host behind a shared NAT can exhaust.
	VERSION=$(resolve_latest)
	[ -n "$VERSION" ] || die "could not determine the latest version.
Set KVX_VERSION to install a specific one, for example:
  KVX_VERSION=v0.4.0 sh install.sh"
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

# Provenance says the archive was built by the project's release workflow,
# which a checksum alone cannot: whoever can replace the release can replace
# checksums.txt too. Verified only when the GitHub CLI is present, since a
# jump host usually has neither gh nor cosign.
if command -v gh >/dev/null 2>&1; then
	if gh attestation verify "$tmp/$archive" --repo "$REPO" >/dev/null 2>&1; then
		echo "Provenance verified (built by $REPO's release workflow)."
	else
		echo "Note: could not verify provenance with gh. The checksum matched;" >&2
		echo "      run 'gh attestation verify <file> --repo $REPO' yourself to check." >&2
	fi
fi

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
