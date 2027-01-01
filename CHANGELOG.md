# Changelog

Each release has one section here; the release workflow uses it as the GitHub release notes.

## Unreleased

- Clearer message when an upload did not finish

## 0.1.1

Your hosts are now encrypted, SSHivo updates itself, and large uploads survive a lost connection. **This is still a
test build:** keep a backup, which the new Export button makes easy.

### Before you install

- **Installing over 0.1.0 keeps your data.** 0.1.0 cannot update itself, so download this version by hand. From now on
  updates are automatic.
- If you have a vault, your hosts move into it the next time you unlock it. **0.1.0 cannot read them after that**, so
  copy the data folder first if you might go back (Windows: `%AppData%\sshivo`).
- Recovery key files made with 0.1.0 can no longer be loaded. Typing the code from the file still works, or create a new
  one under Keys & vault
- If you forget the master password, your hosts are lost together with your keys. Create a USB recovery key under
  Keys & vault, or keep an export.

### Downloads

| System | File |
|---|---|
| Windows 10/11, 64-bit Intel/AMD | `sshivo-v0.1.1-windows-amd64-setup.exe` (installer, no admin rights needed) |
| Linux, 64-bit Intel/AMD | `sshivo-v0.1.1-linux-amd64.tar.gz` (needs GTK 3 and WebKitGTK 4.1) |
| macOS 13 or later, Apple silicon and Intel | `sshivo-v0.1.1-macos-universal.zip` |

The builds are not signed with a paid certificate, so Windows SmartScreen and macOS Gatekeeper will warn on first
start. The [README](https://github.com/Mokshj204/sshivo#install) explains what to do. `SHA256SUMS.txt` has the checksums.

### New

- **Encrypted hosts:** with a vault, hosts, groups, snippets and known hosts are encrypted and stay hidden until you
  enter the master password. Open connections keep running when the vault locks
- **Export and import** (Settings > Backup): everything in one password-protected file, for a backup or a new computer.
  Import also reads the `data.json` of an old data folder
- **Automatic updates:** checks GitHub at most twice a day and installs after you close SSHivo, never while you work.
  There is a "Check for updates" button, and you can turn it off in Settings
- **Resumable uploads:** uploads of 8 MB and more continue after a lost connection, with the Resume button or by
  uploading the same file again
- **Faster uploads** to distant servers: 4 to 5 times faster in our tests

### Changed

- The name is now written **SSHivo**. File names and your data folder stay the same

### Safer

- The old file on the server stays intact until the new one has arrived completely and its size was checked
- SSHivo asks before it replaces files on the server, and before closing a pane, a tab or the app during a transfer
- Files uploaded from Windows get the server's normal permissions instead of being writable by everyone
- The vault no longer opens without the master password unless you choose that

### Fixed

- Typing `exit` in a terminal no longer stops an upload that was dropped on it
- "Fix imported hosts" no longer creates duplicates
- Turning off "Remember the vault" in Settings now really removes its key from the system's credential store
- A slow line during a large upload is no longer mistaken for a lost connection

### Known limits

- Updates are checked against the release's checksums, but are not signed yet.
- Downloads cannot be resumed.
- The Linux and macOS builds are only checked automatically (unit tests, a launch test and a real update), not used by
  hand yet.
- Cloud import, serial ports and real FIDO2 hardware keys have not been tested against the real thing.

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
