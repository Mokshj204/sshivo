# Problems and fixes

## Connecting

**The connection times out or is refused.** Check the address and port. Then check that the server is on and that its firewall,
or your cloud provider's, allows SSH from where you are.

**Login fails, but the password is right.** The server may only accept keys, or not allow that user. Cloud servers often use a
fixed name, such as `ubuntu`, `ec2-user` or `root`.

**"Too many authentication failures".** SSHivo offered several keys before the right one. Edit the host, and under **More
options** set **Authentication method** to **Private key** or **Password**.

**"The host key has changed".** Expected after reinstalling a server. Otherwise, press Cancel and read
[Known hosts](vault-and-keys.md#known-hosts).

**"Signed in, but the server would not open a session".** The login worked, but that account has no shell. This is normal for
GitHub and for accounts that are only for file transfer.

## Terminal

**It is blank, or text looks broken.** Turn off Settings > Terminal > **GPU-accelerated rendering** and open a new terminal.

**Ctrl+W closed my tab.** SSHivo uses that shortcut. See [Copy, paste and find](terminal.md#copy-paste-and-find).

## Files

**Dropped files go to the home folder.** SSHivo could not see which folder the terminal is in, for example because the server
is not Linux. Type the folder you want on the upload card.

**Dropped files go to an older folder.** Inside `sudo su`, `tmux` or `screen`, SSHivo may only see the folder you were in before
you started it. Use the file manager to choose the folder yourself.

**"Permission denied".** Your user may not write there. Upload to your home folder, then move the file with `sudo mv`.

**"This server has no file transfer (SFTP)".** See [Using scp instead](files.md#using-scp-instead).

## Vault

**I forgot the master password.** Use your [recovery key](vault-and-keys.md#recovery-key). You can also delete the vault and
import a [backup](backup-and-updates.md#import). With neither, the contents cannot be recovered by anyone.

**My hosts are gone.** The vault is probably locked. Press **Vault locked** at the bottom of the sidebar.

## Starting and updating

**Windows or macOS blocks the app.** See the [install notes](https://github.com/Mokshj204/sshivo#install).

**The window does not open on Windows.** SSHivo needs Microsoft's WebView2 Runtime. Windows 11 has it; on Windows 10 you may
need to install it from Microsoft.

**No update is offered.** Press **Check for updates** under Settings > About. Copies that were not installed, and ones you built
yourself, do not update themselves.

## Still stuck?

[Report it](https://github.com/Mokshj204/sshivo/issues/new?template=bug_report.yml) with your system, your SSHivo version, and
what you did. Remove server addresses, usernames and passwords first, because reports are public.

---

← [Look and settings](settings.md) · [All guides](README.md)
