# Hosts

A host is a saved connection: an SSH server, a local shell or a serial port.

## Connect

- **Double-click** a host, or press **Connect**.
- Press **Ctrl+K** and type part of its name.
- Press **+** in the tab bar to pick a saved connection.

The other buttons on a host are **Files** (file manager), **Edit**, **Copy** (duplicate), **Test** (check the connection
without opening a terminal) and **Delete**. The star adds it to **Favorites** at the top.

## Connect without saving

The search box on the Hosts page also accepts an address or a whole `ssh` command:

```
deploy@example.com
deploy@example.com:2222
ssh -p 2222 -i ~/.ssh/id_ed25519 deploy@example.com
```

It understands `-p`, `-l`, `-i` and `-A`. For anything else, save the server as a host.

## Add or edit a host

**+ New host** asks for the basics:

| Field | Meaning |
|---|---|
| Address, Port, Username | Where to connect, and as whom |
| Password | Optional. Saved in the vault. Leave it empty to be asked each time |
| Private key | Optional. A key from the vault, or a key file such as `~/.ssh/id_ed25519` |
| Label | The name in the list |
| Type | SSH, local shell or serial port |
| Group, Tags | For organising. Separate tags with commas |

**More options** has the rest:

| Field | Meaning |
|---|---|
| Authentication method | **Automatic** tries your chosen key, the SSH agent, keys in `~/.ssh`, then the password. Choose one method if the server blocks you after too many attempts |
| Jump host | Connect through another saved host (also called a bastion) |
| Keep-alive | Seconds between heartbeats. 0 uses the value from Settings |
| Forward the SSH agent | Lets the server use your agent's keys. Only for servers you trust |
| Startup command | Runs right after you connect, for example `cd /var/www` |
| Environment variables | Only work if the server allows them (`AcceptEnv`) |
| Colour, Favorite, Notes | For you |

## Groups and tags

- Create a group with **+ New group**, then drag hosts onto its name. Groups can have subgroups.
- To take a host out of its group, drag it onto **Ungrouped**.
- Click a tag to show only the hosts that have it.

## Import hosts

Both are in the **⋯** menu on the Hosts page.

**From `~/.ssh/config`:** choose **Import ssh config…**. Jump hosts are linked when they are in the same file.
`ProxyCommand` is not supported; such hosts get a note.

**From a cloud provider:** choose **Import from cloud…**, pick a provider, enter its credentials, press **Fetch servers**,
tick the ones you want, and import them.

| Provider | What you need |
|---|---|
| DigitalOcean | A personal access token with read access |
| AWS | An access key and a region. It lists EC2 instances in that region |
| Azure | A service principal: tenant ID, client ID, client secret and subscription ID |

Use credentials that can only read. They are used once and forgotten, unless you choose **Save credentials in vault**. This
import has not been tried against the real services yet, so please report how it goes.

## Hosts with a warning

A **!** or **✕** next to a host means something looks wrong, such as a missing key file or a jump host that was deleted.
Hover over it to see why. SSHivo checks this without contacting the server.

---

← [Getting started](getting-started.md) · [All guides](README.md) · [Terminal](terminal.md) →
