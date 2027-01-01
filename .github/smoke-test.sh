#!/usr/bin/env bash
# Unpacks (or on Windows installs) the package in dist/, starts the app with a throwaway data folder and
# checks that it stays up and creates its files. For CI machines only: it
# captures the whole screen into smoke/.
set -euo pipefail
mkdir -p smoke
work=$(mktemp -d)
export SSHIVO_HOME="$work/data"

case "$RUNNER_OS" in
  Linux)
    tar -C "$work" -xzf dist/*.tar.gz
    bin=$(echo "$work"/*/sshivo)
    Xvfb :99 -screen 0 1280x800x24 >/dev/null 2>&1 &
    export DISPLAY=:99
    sleep 2
    ;;
  macOS)
    ditto -x -k dist/*.zip "$work"
    bin=$(echo "$work"/*/Sshivo.app/Contents/MacOS/*)
    ;;
  Windows)
    MSYS_NO_PATHCONV=1 dist/*-setup.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART /CURRENTUSER "/DIR=$(cygpath -w "$work/app")"
    ls -l "$work/app"
    cmp THIRD_PARTY_NOTICES.md "$work/app/THIRD_PARTY_NOTICES.txt"
    cmp LICENSE "$work/app/LICENSE.txt"
    bin="$work/app/sshivo.exe"
    SSHIVO_HOME=$(cygpath -w "$SSHIVO_HOME")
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
ls -A "$work/data"
[ -n "$(ls -A "$work/data/themes")" ] || { echo "no sample themes were written"; exit 1; }
kill "$pid" || true
echo "launch ok"
