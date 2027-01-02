# Look and settings

Changes are saved by themselves.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| Ctrl+K | Search hosts, files, snippets and actions |
| Ctrl+T | New local terminal |
| Ctrl+W | Close tab |
| Ctrl+Tab, Ctrl+Shift+Tab | Next, previous tab |
| Ctrl+1 to Ctrl+9 | Jump to a tab |
| Ctrl+, | Settings |
| Ctrl+Shift+C, Ctrl+Shift+V | Copy, paste in a terminal |
| Ctrl+Shift+F | Find in a terminal |

## Themes

Under **Themes & fonts**:

- **Match system** switches between a light and a dark theme together with your computer. Pick one for each.
- **Dark** and **Light** always use the built-in theme.
- **Custom theme** always uses the one you pick. Ember, Daylight, Gruvbox, Nord, Rose Pine, Tokyo Night, Catppuccin Mocha
  and Neon Black are included.

To make your own, press **Duplicate** on a theme you like, or **New theme**, and change the colours. Themes are JSON files, so you
can share them: **Import theme…** adds one, and **Open themes folder** shows yours. A theme only needs the colours you want to
change:

```json
{
  "base": "dark",
  "colors": { "window": "#101418", "accent": "#4fd1c5" },
  "terminal": { "background": "#0b0e11" }
}
```

## Fonts

Type the name of any installed font, or press **Add font file…** to use a `.ttf`, `.otf`, `.woff` or `.woff2` file. Choose a
fixed-width font for the terminal. Leave the field empty to go back to the theme's font.

## Settings worth knowing

| Setting | Good to know |
|---|---|
| Scrollback lines | How far back you can scroll. More lines use more memory |
| Right-click pastes | Turn it off to get a menu instead |
| GPU-accelerated rendering | Turn it off if text looks broken or the terminal stays blank |
| Keep-alive interval | Stops idle connections from being closed. 30 seconds by default |
| Maximum reconnect attempts | How often SSHivo tries again after a lost connection. 5 by default |
| Save a log of each terminal session | Logs are **not encrypted** and contain everything shown on screen |
| Lock the vault after | Minutes without activity. 0 means never |
| Show hidden files | Names that start with a dot |

---

← [Backup and updates](backup-and-updates.md) · [All guides](README.md) · [Problems and fixes](troubleshooting.md) →
