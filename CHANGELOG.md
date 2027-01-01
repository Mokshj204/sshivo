# Changelog

Each release has one section here; the release workflow uses it as the GitHub release notes.

## Unreleased

- Hosts, groups, snippets and known hosts are encrypted in the vault and hidden until you unlock it. Existing ones are moved in the next time you unlock or create the vault
- The vault no longer offers to open automatically by default
- Sshivo updates itself: it checks at most twice a day, installs after you close it, and has a "Check for updates" button
- Fixing imported hosts no longer creates duplicates
- Uploads are several times faster to distant servers
- Large uploads (8 MB and up) can be resumed after a lost connection, with the Resume button or by uploading the same file again
- The old file on the server stays intact until the new one has arrived completely and its size was checked
- Sshivo asks before it replaces files on the server, and before closing a pane, tab or the app during a transfer
- Typing `exit` in a terminal no longer stops an upload that was dropped on it
- Files uploaded from Windows get the server's normal permissions instead of being writable by everyone

## 0.1.0

First public release. **This is a test build:** keep a copy of anything important, and expect the vault format to
change without migration.

### Downloads

| System | File |
|---|---|
| Windows 10/11, 64-bit Intel/AMD | `sshivo-v0.1.0-windows-amd64-setup.exe` (installer, no admin rights needed) |
| Linux, 64-bit Intel/AMD | `sshivo-v0.1.0-linux-amd64.tar.gz` (needs GTK 3 and WebKitGTK 4.1) |
| macOS 13 or later, Apple silicon and Intel | `sshivo-v0.1.0-macos-universal.zip` |

The builds are not signed with a paid certificate, so Windows SmartScreen and macOS Gatekeeper will warn on first
start. The [README](https://github.com/Mokshj204/sshivo#install) explains what to do. `SHA256SUMS.txt` has the checksums.

### What is in it

- SSH with password, key, agent and keyboard-interactive login, jump hosts, agent forwarding and auto-reconnect
- Horizontal or vertical tabs, split panes that share one connection, broadcast input
- SFTP file manager, and drag-and-drop upload into the folder the shell is in
- Local, remote and dynamic (SOCKS5) port forwarding
- Local terminals and serial ports
- Encrypted vault for keys and passwords, with a USB recovery key
- FIDO2 security keys (Windows only)
- Quick connect from a typed `ssh` command, `~/.ssh/config` import, and import from DigitalOcean, AWS EC2 and Azure
- Themes and custom fonts

### Known limits

- The Linux and macOS builds are only checked automatically (unit tests and a launch test), not used by hand yet.
- Cloud import, serial ports and real FIDO2 hardware keys have not been tested against the real thing.
