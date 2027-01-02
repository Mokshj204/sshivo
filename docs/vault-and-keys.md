# Vault and keys

## The vault

The vault encrypts your hosts, groups, snippets, trusted servers, SSH keys, saved passwords and cloud credentials with one
master password. While it is locked, you cannot see your hosts. Connections that are already open keep running.

- **Create:** press **Create vault** at the bottom of the sidebar. The password needs at least 8 characters; a few random
  words are easier to remember and harder to guess.
- **Lock or unlock:** press the same button.
- **Lock by itself:** set **Auto-lock after inactivity** under Keys & vault.
- **Change the password:** Keys & vault > **Change master password…**

**Open automatically** unlocks the vault when SSHivo starts, without the password. It is convenient but less safe: any
program running under your account could open the vault too.

Session logs, if you turn them on, are **not** encrypted.

## Recovery key

If you forget the master password, a recovery key is the only way to open the vault. Without one, its contents are lost,
unless you have a [backup](backup-and-updates.md#import).

**Make one:** Keys & vault > **Create recovery key…**. Save it to a USB drive. The code is shown only once.

**Use it:** on the unlock window, press **Recover with USB key…** and choose a new master password. You can also type the
code.

Treat it like the password itself: anyone with that file and your vault file can open the vault. Making a new one replaces
the old one.

## SSH keys

Keys are safer than passwords. To set one up:

1. Under **Keys & vault**, press **Generate key** and keep **Ed25519**.
2. Press **Deploy…** next to the key and choose a server. SSHivo logs in and adds the key there.
3. Edit the host and choose the key under **Private key**.

Some servers and services, such as GitHub, want you to add the key on their website. Use **Copy public key** for that. Only
ever share the **public** key.

**Import key** adds a key you already have, from a file or pasted text.

## Security keys (Windows)

With a FIDO2 key such as a YubiKey, the private key never leaves the device, and each sign-in needs a touch.

1. Plug it in and press **Security key…** under Keys & vault.
2. Choose **Ed25519**, or **ECDSA** for older devices.
3. Touch the key when asked, and enter its PIN if it has one.

The server needs OpenSSH 8.2 or newer. This has only been tested with a simulated key, not with a real one. On Linux and
macOS, use your security key through ssh-agent.

## Known hosts

SSHivo remembers each server's key and warns you when it changes. If you reinstalled the server, that is expected: compare
the new fingerprint, then press **Replace key & connect**. **If you did not expect it, press Cancel** and ask whoever runs the
server, because someone could be intercepting the connection.

**Known hosts** lists everything you trust. **Forget** removes an entry.

## Delete the vault

**Delete vault…** erases all keys and saved passwords for good. Your hosts are kept only if the vault is unlocked at that
moment.

---

← [Files](files.md) · [All guides](README.md) · [Port forwarding](port-forwarding.md) →
