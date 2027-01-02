# Terminal

![Three split terminal panes on one server](screenshots/terminal.png)

## Tabs

- Right-click a tab to close it, the others, or those to its right. Drag tabs to reorder them.
- Prefer a list on the side? Choose **Vertical** under Settings > Tabs.
- Typing `exit` closes the pane, and the tab when it was the last one.

## Split panes

Press **Split ▸** for a pane on the right or **Split ▾** for one below. Drag the line between panes to resize them. New
panes use the same connection, so you do not log in again.

**Broadcast** sends what you type to every pane in the tab. Check that it is off before running something on only one
server.

## Copy, paste and find

| To | Do this |
|---|---|
| Copy | Select text, then **Ctrl+Shift+C** or right-click |
| Paste | **Ctrl+Shift+V**, or right-click with nothing selected |
| Find | **Ctrl+Shift+F** |
| Open a link | Click it |

Plain **Ctrl+C** still stops the running program. In Settings you can copy text as soon as it is selected, or make
right-click open a menu.

**Ctrl+W, Ctrl+K and Ctrl+T belong to SSHivo**, so they do not reach the shell. Careful if you are used to Ctrl+W deleting
a word: here it closes the tab. Alt+Backspace deletes a word in most shells.

## When the connection drops

SSHivo reconnects by itself, up to 5 times. You get a **new shell**: programs that were running are gone. For long jobs, use
`tmux` or `screen` on the server.

## Snippets

Snippets are commands you save once and run with a click. Add them under **Snippets**, then use **⌘ Snippets** above a
terminal, or Ctrl+K. They run immediately, without asking. **Run in all panes** sends a snippet to every pane of the tab.

## Local terminals

**Ctrl+T** opens a shell on your own computer. On Windows that can be PowerShell, Command Prompt, Git Bash or WSL. Choose
which under Settings > Terminal > **Default shell**.

## Serial ports

Press **Serial port…** on the Hosts page, pick the port and speed, and press **Open**. To save one, create a host of the type
**Serial port**. Serial ports have not been tested with real devices yet.

---

← [Hosts](hosts.md) · [All guides](README.md) · [Files](files.md) →
