<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="branding/sshivo-symbol-on-dark.svg">
    <img src="branding/sshivo-symbol-on-light.svg" alt="SSHivo logo: two mirrored letters S" width="140" height="140">
  </picture>
  <h1>SSHivo</h1>
  <p><b>A lightweight SSH client for Windows, macOS and Linux</b></p>
  <p>
    <a href="https://github.com/Mokshj204/sshivo/releases">Download</a> ·
    <a href="#install">Install</a> ·
    <a href="docs/README.md">Guide</a> ·
    <a href="#features">Features</a> ·
    <a href="CHANGELOG.md">Changelog</a> ·
    <a href="CONTRIBUTING.md">Contribute</a>
  </p>
  <p>
    <a href="https://github.com/Mokshj204/sshivo/actions/workflows/ci.yml"><img src="https://github.com/Mokshj204/sshivo/actions/workflows/ci.yml/badge.svg?branch=main" alt="Checks"></a>
  </p>
</div>

Terminals, file transfer, port forwarding and an encrypted vault for your keys, in one small app of about 16 MB. It is
written in Go with a Svelte interface on [Wails](https://wails.io), and uses the system's web view instead of Electron.

<p align="center">
  <img src="docs/screenshots/terminal.png" alt="Three split terminal panes on one server" width="900">
</p>

| Your servers, in groups | Files on both sides |
|---|---|
| ![Host list with groups and tags](docs/screenshots/hosts.png) | ![File manager with local and remote folders](docs/screenshots/files.png) |

**Drop a file onto a terminal to upload it. If the connection breaks, press Resume:**

![An upload that stops at 64 percent and continues after pressing Resume](docs/screenshots/resume-upload.gif)

<sub>The pictures show made-up servers.</sub>

**Status: test build.** It has not had an independent security review, and the vault format may change without migration.

## Install

Download the file for your system from the [releases page](https://github.com/Mokshj204/sshivo/releases).
Every release has a `SHA256SUMS.txt` to check the download against.

**Windows 10/11 (64-bit Intel/AMD)**: run `sshivo-<version>-windows-amd64-setup.exe`. It installs for your user without
admin rights. The installer is not code-signed, so SmartScreen may warn: choose "More info", then "Run anyway". SSHivo
needs the WebView2 runtime, which Windows 11 already has. Uninstalling keeps your hosts, settings and vault.

**Linux (64-bit Intel/AMD)**: install GTK 3 and WebKitGTK 4.1, then unpack and run. It is built on Ubuntu 22.04, so it
needs a distribution of about that age or newer.

    sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0    # Debian/Ubuntu
    sudo dnf install gtk3 webkit2gtk4.1                # Fedora
    tar xzf sshivo-<version>-linux-amd64.tar.gz
    ./sshivo-<version>-linux-amd64/sshivo

For a menu entry, put `sshivo` on your PATH, `sshivo.desktop` in `~/.local/share/applications` and `sshivo.png` in
`~/.local/share/icons`.

**macOS 13 or later (Apple silicon and Intel)**: unzip `sshivo-<version>-macos-universal.zip` and move `SSHivo.app` to
Applications. The app is not notarised by Apple, so macOS blocks the first start: try to open it once, then go to
System Settings > Privacy & Security and choose "Open Anyway".

The Linux and macOS builds pass the unit tests and a launch test on GitHub's machines, but nobody has used them by hand yet.

## Guide

New to SSHivo? [Getting started](docs/getting-started.md) takes you to your first connection, and the
[guide](docs/README.md) covers everything else: files, vault and keys, port forwarding, backups, settings and common problems.
It is also a [website](https://mokshj204.github.io/sshivo/) with search.

## Features
- SSH (password, key, agent, keyboard-interactive), jump hosts, agent forwarding, keepalive, auto-reconnect, startup commands, TOFU host-key checks
- Tabs: **horizontal or vertical** (Settings > Tabs, or command palette); split panes; broadcast input
- SFTP dual-pane file manager with transfer queue and remote text editor
- Drag files onto a terminal to upload them, or press Download to get files from the folder you are in
- Large uploads and downloads can be resumed after a lost connection; nothing extra is needed on the server
- Port forwarding: local, remote, dynamic (SOCKS5)
- Local terminals (ConPTY / pty) and serial ports
- Encrypted vault (Argon2id + XChaCha20-Poly1305) for keys and saved passwords; key generate/import/deploy
- The vault also encrypts your hosts, groups, snippets and known hosts, which stay hidden until you enter the master password
- Export and import everything in one password-protected file
- Updates itself from GitHub releases after you close it (can be turned off)
- Snippets, groups, tags, favourites, ~/.ssh/config import
- Cloud import: DigitalOcean, AWS EC2, Azure VMs
- Themes and fonts: drop JSON files in the themes folder (Spotifast-style, see `internal/themes/samples/`) and fonts in the fonts folder; reload from Themes & fonts

Security keys (FIDO2, Windows): create `ed25519-sk` / `ecdsa-sk` keys on a YubiKey or similar from
Keys & vault -> "Security key...", or point a host at an existing OpenSSH `*_sk` key file (unencrypted).
Signing asks for a touch (and the PIN if the key has one). Support comes from Yubico's libfido2 1.17.0 DLLs,
embedded in the exe and unpacked to `<data dir>/native` on first use (hash-checked before loading).
This has been tested with a software authenticator only, not with real hardware. Importing resident keys
from a token (`ssh-keygen -K`) is not implemented.

Vault recovery: Keys & vault -> "Create recovery key..." shows a code once and saves `sshivo-recovery.key` to a USB
drive or folder. "Recover with USB key" on the unlock screen then lets you set a new master password.
Anyone holding that file and your vault file can open the vault, so treat the USB drive like a password.

Not included yet: Mosh, vault sync/backend, mobile apps (see ROADMAP.md). Project layout and working notes for
developers and agents are in CLAUDE.md.

## What leaves your computer

SSHivo has no account, no tracking and no servers of its own. Besides the servers and cloud providers you connect to, it
only asks `api.github.com` for new releases: at most twice a day by itself, and whenever you press "Check for updates".
Downloads are checked against the release's SHA-256 checksums before they are installed. You can turn automatic updates
off in Settings.

## Build
    go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
    wails build          # -> build/bin/sshivo.exe
    wails dev            # live development

Needs Go 1.27 and Node.js. On Linux, also install `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` and add `-tags webkit2_41`.
See [CHANGELOG.md](CHANGELOG.md) for what changed in each version.

Data lives in `%AppData%\sshivo` on Windows, `~/.config/sshivo` on Linux and `~/Library/Application Support/sshivo` on
macOS (set `SSHIVO_HOME` to override, or put a `sshivo-data` folder next to the exe for portable mode).

Builds you make yourself are development builds: they use `sshivo-dev` instead of `sshivo` there, so they never touch the
data of an installed release. To build a release version, add `-ldflags "-X sshivo/internal/paths.channel=release"`.

## Feedback

SSHivo is young, and hearing what does not work for you helps most.
[Report a problem](https://github.com/Mokshj204/sshivo/issues/new?template=bug_report.yml) or
[open an issue](https://github.com/Mokshj204/sshivo/issues/new/choose) with an idea or a question.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for how to report bugs, set up the project and send changes.

## License

SSHivo is licensed under the [Apache License 2.0](LICENSE). Third-party components keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
