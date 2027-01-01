#!/usr/bin/env bash
# Unpacks (or on Windows installs) the package in dist/, starts the app and checks that it
# stays up and uses the release data folder ("sshivo", not "sshivo-dev"). For CI
# machines only: it uses the real user folders and captures the screen into smoke/.
set -euo pipefail
mkdir -p smoke
work=$(mktemp -d)

case "$RUNNER_OS" in
  Linux)
    tar -C "$work" -xzf dist/*.tar.gz
    bin=$(echo "$work"/*/sshivo)
    Xvfb :99 -screen 0 1280x800x24 >/dev/null 2>&1 &
    export DISPLAY=:99
    sleep 2
    data="${XDG_CONFIG_HOME:-$HOME/.config}/sshivo"
    ;;
  macOS)
    ditto -x -k dist/*.zip "$work"
    bin=$(echo "$work"/*/SSHivo.app/Contents/MacOS/*)
    data="$HOME/Library/Application Support/sshivo"
    ;;
  Windows)
    MSYS_NO_PATHCONV=1 dist/*-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER "/DIR=$(cygpath -w "$work/app")"
    ls -l "$work/app"
    cmp THIRD_PARTY_NOTICES.md "$work/app/THIRD_PARTY_NOTICES.txt"
    cmp LICENSE "$work/app/LICENSE.txt"
    bin="$work/app/sshivo.exe"
    data="$(cygpath -u "$APPDATA")/sshivo"
    ;;
esac

"$bin" > smoke/app.log 2>&1 &
pid=$!
sleep 25
case "$RUNNER_OS" in
  Linux) import -window root smoke/screen.png || true ;;
  macOS) screencapture -x smoke/screen.png || true ;;
esac
cat smoke/app.log
kill -0 "$pid" || { echo "the app exited by itself"; exit 1; }
ls -A "$data"
[ -n "$(ls -A "$data/themes")" ] || { echo "no sample themes were written"; exit 1; }
if [ "$RUNNER_OS" = Windows ]; then
  # An update is started by the app while it closes: setup has to wait for it, and start it again.
  MSYS_NO_PATHCONV=1 dist/*-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER /UPDATE=1 /RELAUNCH=1 &
  setup=$!
  sleep 6
  kill -0 "$pid" || { echo "setup closed the running app"; exit 1; }
  taskkill //F //IM sshivo.exe >/dev/null
  wait "$setup" || { echo "the update failed"; exit 1; }
  sleep 5
  tasklist | grep -qi sshivo.exe || { echo "the app was not started again"; exit 1; }
  taskkill //F //IM sshivo.exe >/dev/null
  echo "update ok"
fi
kill "$pid" 2>/dev/null || true
echo "launch ok"
