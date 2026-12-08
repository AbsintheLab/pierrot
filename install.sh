#!/bin/sh
# Installs the latest Pierrot release:
#   curl -fsSL https://raw.githubusercontent.com/AbsintheLab/pierrot/main/install.sh | sh
# PIERROT_INSTALL_DIR picks the folder. The default is /usr/local/bin, with
# sudo when it is not writable, the same as `make install-bin`.
set -eu

url=https://github.com/AbsintheLab/pierrot/releases/latest/download
dir=${PIERROT_INSTALL_DIR:-/usr/local/bin}

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  FreeBSD) os=freebsd ;;
  *) echo "unsupported operating system: $(uname -s)" >&2; exit 1 ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

bin=pierrot-$os-$arch
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"

curl -fsSL -o "$bin" "$url/$bin"
curl -fsSL -o checksums.txt "$url/checksums.txt"

# macOS has shasum and FreeBSD has sha256 instead of sha256sum
want=$(grep " $bin\$" checksums.txt | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then
  got=$(sha256sum "$bin" | cut -d' ' -f1)
elif command -v shasum >/dev/null 2>&1; then
  got=$(shasum -a 256 "$bin" | cut -d' ' -f1)
else
  got=$(sha256 -q "$bin")
fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
  echo "checksum mismatch for $bin, nothing was installed" >&2
  exit 1
fi

mkdir -p "$dir" 2>/dev/null || sudo mkdir -p "$dir"
sudo=
if [ ! -w "$dir" ]; then sudo=sudo; fi
$sudo install -m 0755 "$bin" "$dir/pierrot"
echo "installed $dir/pierrot"
