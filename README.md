# Sshivo

A lightweight SSH client for Windows/macOS/Linux. Go backend + Svelte/TypeScript UI on Wails v2 (WebView2, no Electron, ~14 MB binary).

Name is a placeholder.

## Features
- SSH (password, key, agent, keyboard-interactive), jump hosts, agent forwarding, keepalive, auto-reconnect, startup commands, TOFU host-key checks
- Tabs: **horizontal or vertical** (Settings > Tabs, or command palette); split panes; broadcast input
- SFTP dual-pane file manager with transfer queue and remote text editor
- Port forwarding: local, remote, dynamic (SOCKS5)
- Local terminals (ConPTY / pty) and serial ports
- Encrypted vault (Argon2id + XChaCha20-Poly1305) for keys and saved passwords; key generate/import/deploy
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

## Build
    go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
    wails build          # -> build/bin/sshivo.exe
    wails dev            # live development

Data lives in `%AppData%\sshivo` (set `SSHIVO_HOME` to override, or put a `sshivo-data` folder next to the exe for portable mode).

## License

Sshivo is licensed under the [Apache License 2.0](LICENSE). Third-party components keep their own licenses; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
