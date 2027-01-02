# Getting started

## 1. Install

Get the file for your system from the [releases page](https://github.com/Mokshj204/sshivo/releases) and follow the
[install notes](https://github.com/Mokshj204/sshivo#install). Windows and macOS warn on the first start, because the builds are not signed with
a paid certificate. The notes explain what to click.

## 2. Connect to a server

The quickest way, without saving anything:

1. Open **Hosts**.
2. Type `user@server` in the search box, for example `deploy@203.0.113.10`, and press **Enter**.

To save the server for next time:

1. Press **+ New host**.
2. Fill in **Address** and **Username**. The port is 22 unless your provider says otherwise.
3. Enter a **Password** or pick a **Private key**. Leave both empty to be asked when connecting.
4. Press **Save & connect**.

## 3. Trust the server

The first time, SSHivo shows the server's **fingerprint**. Compare it with the one from your provider or administrator if
you can, then press **Trust & connect**. SSHivo remembers it and warns you if it ever changes.

## 4. Create a vault

Saving a password asks you to create a **vault**: an encrypted store with one master password. It also encrypts your list
of hosts. Without a vault, hosts are saved unencrypted on your computer.

**Nobody can reset the master password.** Right after creating the vault, make a
[recovery key](vault-and-keys.md#recovery-key) or a [backup](backup-and-updates.md#export).

## Finding your way around

![The host list, with the sidebar on the left](screenshots/hosts.png)

- **Sidebar:** Hosts, Keys & vault, Snippets, Port forwarding, Known hosts, Cloud import, Themes & fonts, and Settings.
- **Tabs:** every terminal and file manager opens in its own tab. **Home** brings you back to the sidebar.
- **Ctrl+K:** search for a host or an action from anywhere. This is the fastest way to do most things.

---

[All guides](README.md) · [Hosts](hosts.md) →
