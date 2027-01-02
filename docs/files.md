# Files

SSHivo moves files over the same SSH connection (SFTP). Nearly every server supports it, and nothing extra, such as
`rsync`, has to be installed there.

## Upload by dropping

Drag files or folders from your computer onto a terminal.

- On most Linux servers, they go straight to **the folder you are in**.
- If SSHivo cannot be sure of that folder, it shows the destination first, so you can change it.

![An upload that stops and continues after pressing Resume](screenshots/resume-upload.gif)

## Download

**From a terminal (from 0.1.1):** press **⤓ Download** above it. The file manager opens in the folder you are in.

**From the Hosts page:** press **Files** next to the server.

Then:

1. On the **left** (your computer), open the folder to save to.
2. On the **right** (the server), select files or folders. Ctrl+click picks several, Shift+click picks a range.
3. Press **←** between the two sides, or drag the files to the left.

**Download to…** lets you pick the folder in a normal window instead. You cannot drag files from SSHivo to your desktop.

## The file manager

![Your computer on the left, the server on the right](screenshots/files.png)

| To | Do this |
|---|---|
| Upload | Select on the left and press **→**, or press **Upload files…** |
| Go to a folder | Type its path at the top and press Enter. `~` is your home folder on the server |
| Go up | Backspace |
| Edit a text file on the server | Double-click it (up to 2 MB). **Ctrl+S** saves |
| Rename, delete, refresh | F2, Delete, F5 |
| Change permissions | Right-click > **Permissions…**, then enter a number such as 644 |
| Show hidden files | Settings > Files |

**Deleting is permanent**, on the server and on your computer. Nothing goes to the recycle bin.

## Resume after a lost connection

Press **Resume** under **Transfers**, or start the same transfer again. It continues near where it stopped if:

- the file is **8 MB or larger**, and
- it has not changed since.

Uploads can do this in every version; downloads **from 0.1.1**.

Until it is complete, the file is kept next to its destination with a name ending in `.part`. **Cancel** removes it. If a
transfer failed and you do not want to continue, you can delete it yourself.

## Replacing files

SSHivo asks before replacing files on the server, and **from 0.1.1** also before replacing files on your computer. In 0.1.0, a
download overwrites a file with the same name.

## Using scp instead

The upload card can show the matching `scp` command. **From 0.1.1**, you can also right-click files on the server and choose
**Copy scp command**. Run it in a terminal on your own computer. `scp` cannot resume, and it cannot use keys that exist only in
the SSHivo vault.

If a server has no SFTP, file transfer in SSHivo does not work there. The old scp protocol may:

```
scp -O user@server:/path/to/file .
```

---

← [Terminal](terminal.md) · [All guides](README.md) · [Vault and keys](vault-and-keys.md) →
