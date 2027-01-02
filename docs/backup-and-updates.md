# Backup and updates

## Export

1. Open Settings > Backup and press **Export…**.
2. Choose a password of at least 8 characters, and a place to save the file.

The file holds your hosts, groups, snippets, trusted servers, settings, themes, keys, passwords and cloud credentials. It is
encrypted with that password. **Without the password nobody can open it, not even you.** Font files are not included.

Keep the file somewhere other than this computer, and make a new one after important changes.

## Import

1. Open Settings > Backup and press **Import…**.
2. Choose the `.sshivo` file, enter its password and press **Open**.
3. Check the summary and press **Import**.

Importing only **adds** what is missing. It changes nothing you already have, except your settings if you tick that box.

## Move to a new computer

Export on the old one, install SSHivo on the new one, and import. You choose a new master password there. Check that you can
connect before you erase the old computer.

## Updates

SSHivo looks for a new version at most twice a day, downloads it, and installs it **after you close the app**, so it never
interrupts your work. To update sooner, press **Check for updates** under Settings > About, then **Restart to update**.

Turn off **Update automatically** to decide yourself.

On Linux and macOS, if SSHivo cannot replace itself, download the new version from the
[releases page](https://github.com/Mokshj204/sshivo/releases).

## Where your data is

| System | Folder |
|---|---|
| Windows | `%AppData%\sshivo` |
| Linux | `~/.config/sshivo` |
| macOS | `~/Library/Application Support/sshivo` |

Settings > About > **Open** shows the folder. Uninstalling SSHivo keeps it; delete it yourself to remove everything.

**Portable mode:** put a folder named `sshivo-data` next to the program, and SSHivo keeps everything in there.

---

← [Port forwarding](port-forwarding.md) · [All guides](README.md) · [Look and settings](settings.md) →
