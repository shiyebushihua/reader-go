#!/usr/bin/env bash
set -euo pipefail

SERVER_VER=$(sed -n 's/^const Version = "\([^"]*\)"/\1/p' internal/server/server.go | head -n 1)
PKG_VER=$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' web/package.json | head -n 1)
APP_VER=$(sed -n "s/^const appVersion = ref('\([^']*\)').*/\1/p" web/src/App.vue | head -n 1)

if [ -z "$SERVER_VER" ] || [ -z "$PKG_VER" ] || [ -z "$APP_VER" ]; then
  echo "ERROR: failed to parse version (server.go='$SERVER_VER', package.json='$PKG_VER', App.vue='$APP_VER')" >&2
  exit 1
fi

if [ "$SERVER_VER" != "$PKG_VER" ] || [ "$SERVER_VER" != "$APP_VER" ]; then
  echo "ERROR: version mismatch across files:" >&2
  echo "  internal/server/server.go : $SERVER_VER" >&2
  echo "  web/package.json          : $PKG_VER" >&2
  echo "  web/src/App.vue           : $APP_VER" >&2
  exit 1
fi

if [ "${1:-}" != "" ]; then
  TAG="$1"
  EXPECTED="v${SERVER_VER}"
  if [ "$TAG" != "$EXPECTED" ]; then
    echo "ERROR: git tag '$TAG' does not match repo version '$EXPECTED'" >&2
    exit 1
  fi
fi

echo "$SERVER_VER"
