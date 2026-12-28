#!/bin/sh
# Verified Hex install for Muse's headless cloud VM.
# The upstream installer refuses to run as root and installs desktop /
# autostart / systemd entries, none of which apply here. This does the
# same verified download (size + SHA-256 + ed25519 release signature,
# same key as upstream install-linux.sh) into this directory instead.
set -eu

base=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
bin_dir="$base/bin"
support_dir="$base/support"
origin="https://anoma.ly/release"
channel="stable"
target="linux-x64"
signing_key="MCowBQYDK2VwAyEAv60C5iII/xRLXJ0hx+ecfBbGkEKZpDfYVzAwB81P99g="

mkdir -p "$bin_dir" "$support_dir"
temporary=$(mktemp -d)
trap 'rm -rf "$temporary"' EXIT HUP INT TERM

manifest="$temporary/manifest.json"
curl --location --proto '=https' --proto-redir '=https' --fail --silent --show-error \
  --connect-timeout 10 --max-time 60 --max-filesize 1048576 \
  "$origin/hex/desktop/$channel.json" -o "$manifest"

test "$(jq -r '"\(.schema) \(.app) \(.artifact) \(.channel)"' "$manifest")" = "1 hex desktop $channel"
version=$(jq -er .release.version "$manifest")
url=$(jq -er --arg target "$target" '.release.targets[$target].url' "$manifest")
bytes=$(jq -er --arg target "$target" '.release.targets[$target].size' "$manifest")
sha256=$(jq -er --arg target "$target" '.release.targets[$target].sha256' "$manifest")
printf '%s\n' "$version" | grep -Eq '^[0-9A-Za-z][0-9A-Za-z.+_-]{0,127}$'
printf '%s\n' "$bytes" | grep -Eq '^[1-9][0-9]*$'
test "$bytes" -le 536870912
printf '%s\n' "$sha256" | grep -Eq '^[0-9a-f]{64}$'
printf '%s\n' "$url" | grep -Eq '^/([A-Za-z0-9._-]+/)*hex/files/[0-9a-f]{64}/[A-Za-z0-9._-]+$'
host=$(printf '%s\n' "$origin" | sed -E 's#^([a-z]+://[^/]+).*#\1#')

artifact="$temporary/hex"
curl --location --proto '=https' --proto-redir '=https' --fail --silent --show-error \
  --connect-timeout 10 --max-time 600 --max-filesize "$bytes" \
  "$host$url" -o "$artifact"
test "$(wc -c < "$artifact" | tr -d ' ')" = "$bytes"
test "$(sha256sum "$artifact" | awk '{ print $1 }')" = "$sha256"

signature_url=$(jq -er --arg target "$target-sig" '.release.targets[$target].url' "$manifest")
signature_bytes=$(jq -er --arg target "$target-sig" '.release.targets[$target].size' "$manifest")
signature_sha256=$(jq -er --arg target "$target-sig" '.release.targets[$target].sha256' "$manifest")
test "$signature_bytes" = 64
printf '%s\n' "$signature_url" | grep -Eq '^/([A-Za-z0-9._-]+/)*hex/files/[0-9a-f]{64}/[A-Za-z0-9._-]+$'
curl --location --proto '=https' --proto-redir '=https' --fail --silent --show-error \
  --connect-timeout 10 --max-time 60 --max-filesize 64 \
  "$host$signature_url" -o "$temporary/hex.sig"
test "$(sha256sum "$temporary/hex.sig" | awk '{ print $1 }')" = "$signature_sha256"
printf -- '-----BEGIN PUBLIC KEY-----\n%s\n-----END PUBLIC KEY-----\n' "$signing_key" > "$temporary/signing.pem"
printf 'anomaly.hex.linux-artifact.v1\n%s\n' "$sha256" > "$temporary/signed"
openssl pkeyutl -verify -rawin -pubin -inkey "$temporary/signing.pem" \
  -in "$temporary/signed" -sigfile "$temporary/hex.sig" > /dev/null

chmod 755 "$artifact"
reported=$("$artifact" --version 2>/dev/null | awk 'NF { value=$NF } END { print value }')
test "$reported" = "$version"

install -m755 "$artifact" "$bin_dir/.hex.next"
mv -Tf "$bin_dir/.hex.next" "$bin_dir/hex"
printf '%s\n' "$version" > "$base/version.txt"
printf 'Installed Hex %s to %s (signature verified)\n' "$version" "$bin_dir/hex"
