# Changelog

Each release has one section here; the release workflow uses it as the GitHub release notes.

## Unreleased

- **Resumable downloads:** downloads of 8 MB and more continue after a lost connection, with the Resume button or by
  downloading the same file again
- **Download button** above SSH terminals: opens the server's files in the folder you are in
- SSHivo asks before a download replaces files on your computer, and the old file stays intact until the new one is
  complete
- Right-click files on a server to copy the matching `scp` command. For servers without SFTP, the error message shows a
  command that may still work
- Fixed: a small file could be cut short without an error when the connection was lost
- Fixed: downloading a link to a file or folder saved nothing

## 0.1.0

First public release. **This is a test build:** keep a backup, which the Export button makes easy, and expect the vault
format to change without migration.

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
- Uploads of 8 MB and more continue after a lost connection, and the old file on the server stays intact until the new
  one has arrived completely
- Local, remote and dynamic (SOCKS5) port forwarding
- Local terminals and serial ports
- Encrypted vault for keys, passwords, hosts, groups, snippets and known hosts, with a USB recovery key
- Export and import of everything in one password-protected file (Settings > Backup)
- Automatic updates: checks GitHub at most twice a day and installs after you close SSHivo. You can turn it off in
  Settings
- FIDO2 security keys (Windows only)
- Quick connect from a typed `ssh` command, `~/.ssh/config` import, and import from DigitalOcean, AWS EC2 and Azure
- Themes and custom fonts

### Good to know

- If you forget the master password, your hosts are lost together with your keys. Create a USB recovery key under
  Keys & vault, or keep an export.

### Known limits

- Updates are checked against the release's checksums, but are not signed yet.
- Downloads cannot be resumed.
- The Linux and macOS builds are only checked automatically (unit tests and a launch test), not used by hand yet.
- Cloud import, serial ports and real FIDO2 hardware keys have not been tested against the real thing.
