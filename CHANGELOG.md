# Changelog

Each release has one section here; the release workflow uses it as the GitHub release notes.

## 0.1.0

First public release. **This is a test build:** keep a copy of anything important, and expect the vault format to
change without migration.

**Downloaded 0.1.0 before 10:00 UTC on 1 January 2027? Please download it again.** The first files were replaced under the
same version number. They had a security problem on Windows: a hostile server could make a file download land outside the
folder you chose. The new files also fix text being pasted twice with Ctrl+Shift+V and terminal output appearing out of
order under load. To check a file you have, compare it with `SHA256SUMS.txt`.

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
