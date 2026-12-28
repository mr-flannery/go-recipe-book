#!/usr/bin/env bash
# Installs the Railway CLI version pinned in package.json. This replaces the install
# script of the npm package, which only works with vulnerable versions of tar.
set -euo pipefail

target_dir=${1:?usage: install.sh <target directory>}
version=$(node -p 'require(process.argv[1]).dependencies["@railway/cli"]' "$(cd "$(dirname "$0")" && pwd)/package.json")

mkdir -p "$target_dir"
curl -fsSL --retry 3 "https://github.com/railwayapp/cli/releases/download/v$version/railway-v$version-x86_64-unknown-linux-musl.tar.gz" |
  tar -xz -C "$target_dir" railway
"$target_dir/railway" --version
