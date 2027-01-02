# CLAUDE.md — SSHivo

Read this first. It tells you what the project is, where things live and how the pieces talk to each other, so you
do not have to rediscover it. Keep it accurate: if you change structure, commands or behaviour described here,
update this file in the same change.

## What this is

**SSHivo** is a lightweight desktop SSH client (a Termius-style app) written in Go with a Svelte UI, built on
**Wails v2** (Go backend + WebView2 window, no Electron, ~16 MB exe). The name was `Kestrel` until the owner chose
**SSHivo** (a pun on SSH + Shiva). Write it **SSHivo** wherever people read it (the owner decided this; before
that it was "Sshivo"). Technical names stay lowercase `sshivo` and must not change: module, exe, data dir, keyring entry,
repo and release file names. Licensed Apache-2.0 (`LICENSE`). The repo is `github.com/Mokshj204/sshivo`.

Never copy Termius branding
or its colour palette (default theme is "Ember": dark `#1b1a1f`, accent amber `#ff9e64`).

Owner's decisions to respect:
- **No Mosh.** **No sync backend and no mobile apps yet** (they are on ROADMAP.md).
- Tabs can be **horizontal or vertical** (user setting `tabLayout`).
- Themes work like Spotifast's: one JSON per theme in a `themes` folder, base `dark`/`light`, optional colours that
  inherit from the base. Fonts are dropped in a `fonts` folder (an extension of Spotifast's idea).
- This is a **test build**. Breaking the vault format is fine (no migrations); the owner wipes data and restarts.
  Do not claim production readiness.

## Stack and tooling

| Part | Choice |
|---|---|
| Backend | Go 1.27, module `sshivo`, no cgo (no C compiler is installed or needed) |
| Shell UI | Wails v2.17.1 |
| Frontend | Svelte 5 (runes) + TypeScript + Vite 7, xterm.js (fit, webgl, search, web-links, unicode11) |
| SSH/SFTP | `golang.org/x/crypto/ssh`, `github.com/pkg/sftp` |
| Local terminal | ConPTY (`UserExistsError/conpty`) on Windows, `creack/pty` elsewhere |
| Serial | `go.bug.st/serial` |
| Secrets at rest | Argon2id + XChaCha20-Poly1305; OS keyring via `zalando/go-keyring` |
| FIDO2 | Yubico libfido2 1.17.0 DLLs embedded (Windows only), called through `syscall`, no cgo |

## Commands

Run from the project root `C:\Users\Pulin\Desktop\Dev Cell\sshivo`. `wails` lives in the Go bin dir, which is not
on PATH by default:

```powershell
$env:Path += ";$(go env GOPATH)\bin"
```

| Task | Command |
|---|---|
| Build the app | `wails build` → `build\bin\sshivo.exe`. **Do not use plain `go build` for the exe**: the result prints "Wails applications will not build without the correct build tags" and exits. If you must, use `go build -tags desktop,production -ldflags "-H windowsgui"` after `npm run build` in `frontend`. Plain `go build ./...` / `go vet ./...` are fine as compile checks. |
| Live dev | `wails dev` |
| Regenerate JS bindings after changing/adding an exported `App` method | `wails generate module` (writes `frontend/wailsjs/`) |
| Go checks | `go build ./... ; go vet ./... ; go test ./...` |
| Cross-platform compile check | `$env:GOOS="linux"; go vet ./internal/...` and the same with `darwin` (compile only — never run) |
| Frontend build | `cd frontend; npm run build` |
| Frontend type check | `cd frontend; npm run check` (0 errors and 0 warnings; CI fails on any) |
| Frontend format / lint / tests | `cd frontend; npm run format` (Prettier) / `npm run lint` (ESLint) / `npm test` (Vitest) |
| Go lint and format | `golangci-lint run ./...` (config `.golangci.yml`, includes gofmt) |
| Licence list check | `node .github/check-notices.mjs` |

### Checks on pull requests
`.github/workflows/ci.yml` runs on every pull request, every push to `main` and weekly: Go format and lint for all three
systems, Go tests on all three (with the race detector on Linux and macOS, in random order), frontend format, lint, types
and tests, a Linux and a Windows app build, tidy `go.mod`, committed bindings and the licence list. The vulnerability scan
does not run on pull requests. Push a `ci/**` branch to try changes to it.

### Releasing
`.github/workflows/release.yml` builds Windows (amd64 installer, Inno Setup 6 script `build/windows/sshivo.iss`), Linux (amd64 tar.gz, WebKitGTK 4.1) and macOS (universal
zip, ad-hoc signed only), runs the Go tests and launches each package (`.github/smoke-test.sh`). Pushing a
`release/**` branch is a dry run; pushing a `v*` tag also publishes a GitHub pre-release. For a new version: change
`appVersion` in `app.go` **and** `info.productVersion` in `wails.json` (the workflow checks they match the tag), add a
`## x.y.z` section to `CHANGELOG.md` (it becomes the release notes), then tag `vx.y.z`.
`THIRD_PARTY_NOTICES.md` holds the full licence text of everything shipped (DLLs, linked Go modules on each OS, bundled
JS) and goes into the release. Update it by hand when a dependency is added, removed or upgraded; CI fails if it is stale.

Environment variables:
- `SSHIVO_HOME` — use this directory for all data. **Always set it to a temp dir when launching the app for tests**
  so you never touch the owner's real vault and hosts.
- `SSHIVO_NO_HARDEN=1` — skip process hardening (see Security). Use it if a debugger or tool needs access.
- A `sshivo-data` folder next to the exe switches to portable mode.

**Dev and release builds are separate** (`internal/paths/channel.go`). Every local build (`wails build`, `wails dev`) is a
dev build: data in `%AppData%\sshivo-dev`, its own keyring entry and WebView2 folder, and "(dev)" in the title and
version. Only the release workflow passes `-ldflags "-X sshivo/internal/paths.channel=release"`, which uses the real
`sshivo` names. Use `paths.AppID()` for anything new that is stored per machine.

Data dir default: `%AppData%\sshivo`, or `sshivo-dev` for a dev build (Windows) / user config dir elsewhere. Contents: `data.json` (hosts, groups,
snippets) and `known_hosts` while there is no vault, `library.enc` instead of both once there is one, `settings.json`,
`vault.json`, `update.json`, `updates\`, `themes\`, `fonts\`, `logs\`, `native\` (unpacked FIDO DLLs).

## Rules for working here

- **Do not take screenshots of the whole screen** when smoke-testing; an earlier one captured unrelated private
  content. Check the app by launching it and inspecting the process/window title and data dir instead.
- The Edit and Write tools refuse to change an existing file you have not **Read** in this session. Read first.
- `wails.json` must not carry an author name/email (the template once filled in someone else's).
- Keep colours in CSS variables from the theme; do not hard-code colours in components. The one exception is the
  logo's brand red in `Logo.svelte`.
- Be honest in reports about what is untested (below).
- Never leave a test instance of the app running; stop it. If hardening ever blocks termination, see Security.

## Layout

```
sshivo/
├── main.go            Wails entry: window options, embeds frontend/dist, /_fonts/<file> asset handler
├── app.go             App struct, startup/shutdown, terminal registry, prompt plumbing, event emit helpers
├── api_data.go        Hosts/groups/snippets/settings CRUD, known hosts, ssh_config import, cloud import, forwards, clipboard
├── api_term.go        Open SSH/quick/local/serial terminals, write/resize/close, list shells & serial ports
├── api_files.go       SFTP operations + local file system helpers + file/folder pickers
├── api_vault.go       Vault create/unlock/lock/reset, keys, host passwords, deploy key
├── api_recovery.go    USB recovery key: create/save/find/read/recover/remove, removable drives
├── api_drop.go        Drag-and-drop upload: PrepareDrop / StartDrop / ScpCommand
├── api_fido.go        Security-key (FIDO2) status, generate key, cancel
├── api_backup.go      Export to and import from one password-protected file
├── api_update.go      Update status, manual check, restart to update, install on quit
├── api_themes.go      Theme/font list/get/save/delete/import, open folders
├── wails.json         Wails project config
├── docs/              User guide (README.md is its index). Update it when something a user sees changes; mark what is
│                      not released yet with "(from x.y.z)". screenshots/: the real UI, fake backend, made-up servers.
│                      GitHub Pages serves it at mokshj204.github.io/sshivo (_config.yml: theme, page order); links
│                      to files outside docs/ must be full URLs
├── branding/          Logo masters (SVG): symbol, light/dark app icon, symbol on light/dark; renders/ = PNG previews
├── LICENSE            Apache-2.0
├── CONTRIBUTING.md    Rules for outside contributors; keep in line with this file
├── CHANGELOG.md       One section per version; source of the GitHub release notes
├── .github/           Workflows (ci.yml: PR checks, release.yml), the CI launch test, the licence list check
├── ROADMAP.md  README.md  THIRD_PARTY_NOTICES.md  CLAUDE.md
├── internal/
│   ├── paths/         Data-dir resolution (SSHIVO_HOME, portable, user config dir)
│   ├── model/         Plain data types shared everywhere: Host, Group, Snippet, Forward, Settings, DefaultSettings
│   ├── store/         settings.json, and the library (hosts, groups, snippets, known hosts): plain or library.enc
│   ├── backup/        Export file format
│   ├── update/        GitHub releases: find, download, verify, install per system
│   ├── vault/         Encrypted vault v2 (keys, host passwords, cloud creds, recovery key)
│   ├── secmem/        Locked/encrypted memory buffer for the vault data key + process hardening
│   ├── sshx/          SSH client: auth, dial/jump chain, connection pool, sessions, forwards, SFTP, drop helpers
│   │                  (cwd.go, scpcmd.go), host keys, sk keys, key tools
│   ├── termx/         Terminal interface + output Sink (batching); local PTY; serial
│   ├── fido/          libfido2 loader and API (Windows impl embeds DLLs under native/, stubs elsewhere)
│   ├── themes/        Theme manager, validation, file watcher, fonts; samples/*.json embedded
│   ├── cloud/         DigitalOcean, AWS EC2 (hand-rolled SigV4), Azure VMs (client-credentials + ARM REST)
│   └── drives/        Removable-drive detection (Windows API / Linux & macOS mount dirs)
└── frontend/src/
    ├── main.ts  App.svelte        Mounts the app; global shortcuts and layers (all tabs stay mounted)
    └── lib/
        ├── api.ts                 `api` proxy to `window.go.main.App[name]`, `on(event, cb)`, errText, b64ToBytes
        ├── backend.ts             Types of every Go method; the type check fails when it does not match wailsjs/
        ├── terminalKeys.ts        Copy, paste and search shortcuts inside a terminal
        ├── types.ts               TS mirrors of Go models + frontend-only pane/tab types
        ├── store.svelte.ts        The single `app` $state object + actions (refresh, openHost, tabs, dialogs, toasts, event wiring)
        ├── theme.ts               Applies a theme as CSS variables, fonts (@font-face from /_fonts/), xterm theme
        ├── Terminal.svelte        xterm.js instance bound to one Go terminal
        ├── PaneTree / TermTab     Split panes (flat id-keyed list, so a split never remounts a pane), broadcast, toolbar
        ├── DropCard.svelte        Floating card for file-drop uploads (progress, destination, scp command)
        ├── Logo.svelte            The mark; left S follows `--text`, right S is the brand red (lighter on dark themes)
        ├── TabBar.svelte          Horizontal OR vertical tabs, drag reorder, Home pinned first
        ├── Home.svelte            Sidebar + routes to views/
        ├── SftpTab.svelte         Dual-pane file manager, transfer queue, text editor
        ├── HostEditor / PromptModal / VaultModal / DialogHost / Toasts / CommandPalette / FidoOverlay
        └── views/                 Hosts, Keys (+vault, recovery), Snippets, Forwards, KnownHosts, Cloud, Themes, Settings
```

Generated or build output (do not edit): `frontend/wailsjs/`, `frontend/dist/`, `build/bin/`.
`frontend/dist` must exist for `go build` (it is embedded); run `npm run build` once on a fresh checkout.

## How it works

### Backend ↔ frontend
- Every exported method on `*App` (in `api_*.go`) becomes a JS function. The frontend calls them through
  `api.<Method>(...)` (`frontend/src/lib/api.ts`). After adding or changing one, run `wails generate module` and update
  `frontend/src/lib/backend.ts`. ESLint is type-aware and strict: no `any`, no `!`, no unhandled promises.
- Go → UI **events** (`runtime.EventsEmit`), subscribed with `on()` in `store.svelte.ts` / components:
  `term:data:<id>` (base64 bytes), `term:state:<id>` ({state,message}), `prompt` / `prompt:cancel`, `themes:changed`,
  `vault:locked`, `transfer:update`, `forward:state`, `sftp:closed:<id>`, `fido:wait`.
- **Prompts**: when SSH needs the user (host key trust, password, passphrase, keyboard-interactive, FIDO PIN),
  Go calls `App.ask` which emits `prompt` and blocks until the UI calls `AnswerPrompt(id, answer)` or the context ends.
  `sshx.Env` carries these callbacks (`Prompt`, `Emit`) plus the store and vault.

### Terminals
`api_term.go` creates a `term` entry in `App.terms` keyed by id. Output goes through `termx.Sink` (batches up to
4 ms / 128 KB) → base64 event. Input arrives via `WriteTerm`. Host kinds: `ssh`, `local` (ConPTY/pty, shell detection
for pwsh/powershell/cmd/Git Bash/WSL), `serial`. Optional session logging to `logs/`.

### SSH (`internal/sshx`)
- `auth.go`: order is explicit key (vault `KeyID` or file `KeyPath`) → ssh-agent (Windows OpenSSH pipe or `SSH_AUTH_SOCK`)
  → default `~/.ssh` keys (only unencrypted ones) → password → keyboard-interactive.
- `conn.go`: dial with jump-host chain (`JumpHostID`, loop guard, max 8), keepalive (`keepalive@openssh.com`).
  The keepalive is the only thing that notices a network that dies silently (up to about 2 minutes with the default 30 s);
  macOS can even miss a normal close, so test servers use a 1 s interval.
- `pool.go`: **connection pool** (see below). Terminals, SFTP and forwards all get their connection from it.
- `session.go`: shell session with PTY, auto-reconnect with backoff, startup command, agent forwarding.
  States: `connecting | connected | reconnecting | closed | error`.
- `forward.go` (local/remote/dynamic SOCKS5, pooled connection), `sftp.go` (pooled connection, 3 concurrent
  transfers; downloads (`download.go`) go through `os.Root` because file names come from the server and may be hostile, see
  `sftp_evil_test.go`), `hostkeys.go` (trust-on-first-use, `known_hosts` in the data dir), `keytool.go`
  (generate/import keys, deploy to `authorized_keys`, test connection), `importconf.go` (`~/.ssh/config` import),
  `sk.go` (FIDO2 `sk-ssh-ed25519` / `sk-ecdsa` signer and key-file import).

### Host checks and ssh_config import
- `importconf.go` must read only values the file actually sets (`cfg.GetAll`), never `cfg.Get`: the library supplies
  defaults such as `IdentityFile ~/.ssh/identity`, which once made every imported host key-based with a missing key.
  A `ProxyCommand` (not supported) is recorded in the host's notes with the prefix `ProxyCommandNote`.
- `hostcheck.go` `CheckHosts` runs **static** checks (no network): empty or malformed address, bad port, missing /
  public-key / non-key key file, deleted vault key (only when the vault is unlocked), broken or looping jump hosts,
  ProxyCommand, no username (warning). `App.CheckHosts()` feeds `app.issues`; `HostsView` shows a flag per host, a
  banner with a "show only these" filter and `RepairImportedHosts` (resets the bogus `~/.ssh/identity` key).

### Quick connect (`sshx.ParseTarget`, `App.OpenQuick`)
The Hosts search box connects without saving when you type `user@host:port` or a pasted `ssh` command (`ssh -p 2222 -i key user@host`). `ParseTarget` accepts `-p -l -i -A` and a few harmless flags, rejects other options and trailing remote commands with a clear message, and handles `ssh://` and bracketed IPv6.

### Logins that give no shell (GitHub, git-shell, SFTP-only)
`Session.once` treats these as **signed in**, not as failures: a refused PTY is noted in the terminal and the shell
request still goes ahead (like OpenSSH); a refused shell or session channel, or a server that ends the session within
10 s before anything was typed, returns a `sessionNote`. `run` shows that as state `closed` with a message starting
"Signed in", never reconnects, and `Terminal.svelte` keeps the server's output readable above a "Signed in, but no
shell" card. Tests use `testServer.mode` (`nopty-greet`, `noshell`, `greet`) in `pool_test.go`.

### Closing sessions
When a shell ends by itself (`exit`: state `closed` with message "" or "Process exited") the pane closes with no card or
dialog, and the tab closes with its last pane. Failures and unexpected drops still show the Reconnect/Close card.
There is no "close this session?" confirmation any more; the only prompt is the quit confirmation above.

### Connection pool (`internal/sshx/pool.go`)
Works like OpenSSH ControlMaster. `Env.Acquire(ctx, sid, host)` returns a `*Lease` on a shared `ssh.Client`; it dials
only if no live connection exists for the same `poolKey` (username, address, port, auth method, key, jump host,
agent-forward). The first pane authenticates and answers prompts; every other pane, SFTP tab, port forward and drop
upload just opens another channel on it, so **splitting a pane never asks for a password again**. Simultaneous callers
wait for the same dial. `Lease.Close()` releases the hold and the connection closes when the last lease goes;
`Lease.Done()` fires when it dies (sessions use it to reconnect). `Env.OpenConnections()` counts live pooled
connections (one per server, not per pane) and drives the quit confirmation. Agent forwarding is set up once per
connection (`Lease.ForwardAgent`). Callers must not close the shared `ssh.Client` directly.

### Quit confirmation (`app.go` `beforeClose`)
Wails `OnBeforeClose` shows a Yes/No `MessageDialog` when `OpenConnections() > 0` ("N SSH connection(s) still open.
Quit and close all connections?"). Windows returns the literal "Yes"/"No", not custom button labels, so `beforeClose`
accepts "Yes", "Quit", "Ok" and "OK". Local terminals do not count.

### Drag-and-drop upload (`api_drop.go`, `internal/sshx/cwd.go`, `scpcmd.go`, `DropCard.svelte`)
Dropping files or folders from Explorer onto an SSH pane uploads them to the folder the shell is currently in.
- **Window setup** (`main.go`): `DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true}`. The frontend registers
  `OnFileDrop` once in `store.svelte.ts` `init`; `leafAt(x,y)` finds the pane under the pointer via `data-leaf` on the
  leaf div in `PaneTree.svelte`. Without `DisableWebViewDrop` WebView2 just opens the file.
- **Where it goes**: each SSH shell is started with env var `LC_SSHIVO_PANE=<pane id>`
  (`paneEnv`, set with `sess.Setenv` in `session.go`; servers only accept `LC_*` by default). `Session.Cwd` runs a
  `sh -c` script over a fresh channel that finds the shell by that variable in `/proc/<pid>/environ` and reads
  `/proc/<pid>/cwd` (source `session`, exact). Fallback: a shell whose `SSH_CONNECTION` matches our local port (source
  `connection`, skipped when the host uses a jump host). Linux servers only; elsewhere it falls back to the SFTP home
  directory. 6 s timeout.
- **Flow**: `PrepareDrop(termID, paths)` returns a `DropPlan` {dest, source, names, command}. If `source` is `session`
  the upload starts at once; otherwise a confirm card with an editable destination appears (`refreshDropCommand` calls
  `ScpCommand` as the destination changes). `StartDrop` queues the transfer on an SFTP session named `drop-<termID>`
  (on the pooled connection, closed in `CloseTerm`), so progress shows in the same `transfer:update` events.
- **Uploads** (`internal/sshx/upload.go`, also used by the file tab): files from 8 MB go to
  `<name>.sshivo-<hash>.part` and are renamed when complete and the size matches, so a broken upload never damages the
  old file. The hash covers the local path, size and time: uploading the same file again continues, an edited one starts
  over. Resuming sends the last 8 MB again because writes can arrive in any order. Chunks grow from 256 KB to 8 MB while
  the link keeps up, so the terminal on the same connection stays usable. `CancelTransfer` removes the part file,
  `StopTransfer` keeps it, `RetryTransfer` resumes and reconnects if needed. `CloseTerm` uses `CloseWhenIdle`, so
  typing `exit` does not stop an upload; closing a pane or tab by hand asks first (`requestCloseTabs`,
  `requestClosePane`).
- **Downloads** (`internal/sshx/download.go`): every file goes to a `.part` file next to its target and is renamed when
  complete. The part is kept for files from 8 MB; its hash covers the server, path, size and time. `Retry`, `Stop` and
  `Cancel` work as for uploads. An early end of file is checked with the server (`endedEarly`), because the SFTP library
  can report a lost connection that way. `DownloadConflicts` asks before replacing. The Download button in `TermTab`
  (`openPaneFiles`, `SftpOpenTerm`) opens a file tab in the shell's folder, also for quick connections.
- **Replacing files**: `DropConflicts` / `UploadConflicts` list what already exists, and the UI asks before overwriting.
- **scp command**: `Env.ScpCommand` only *builds* the equivalent `scp` line for the user to see/copy (adds `-r` for
  folders, `-P`, `-i`, `-J`; double-quoted on Windows). SSHivo never runs it; the upload itself is SFTP.
  `ScpDownloadCommand` does the same for downloads and refuses names that a shell could run (`safeInCommand`), because
  they come from the server.
- `DropCard` closes 6 s after a fully successful upload; the Cancel button stops the transfers.

### Vault (`internal/vault`, file `vault.json`)
- v2 format: a random 32-byte **data key** (DEK) lives in a `secmem.Buf`. It is wrapped by a **password slot**
  (key from Argon2id t=3, m=64 MiB, p=4) and optionally a **recovery slot** (key from HKDF of a random recovery code).
  Contents (key metadata, names) are sealed with the DEK; every secret (private key PEM, key passphrase, host
  password, cloud credentials) is **also** sealed on its own with a labelled AAD, so a JSON dump never holds plaintext.
- Secrets are `[]byte` and must be wiped after use (`Key.Wipe()`, `secmem.Wipe`). `Vault.Key(id)` returns a
  decrypted **copy**; the caller wipes it.
- "Remember" stores the DEK in the OS keyring (service `paths.AppID()`, user `vault-key`) for auto-unlock.
- Recovery code: 32 random bytes shown as base32 in 4-character groups. `RecoveryFileText` / `ParseRecoveryFile`
  define the `sshivo-recovery.key` text format. Recovering sets a new master password and keeps the recovery slot.
- Old v1 vaults are rejected with `ErrOldFormat` (no migration, by decision).
- **Gotcha:** never call `v.save()` (or anything that calls `withDEK`) from inside a `withDEK` callback. `secmem.Buf.Use`
  is now re-entrancy safe, but keep the structure flat anyway.

### Host library and the vault (`internal/store/library.go`)
Owner's decision: with a vault, hosts, groups, snippets and known hosts are encrypted with the vault's data key
(`vault.SealFile`) in `library.enc` and are **not visible until the master password is entered**. Without a vault they are
plain files. `App.openLibrary` runs after every create, unlock, recovery and auto-unlock: it moves plain files in, reads
the result back, then deletes them. A library that cannot be decrypted locks the vault again and is never overwritten.
`LockVault` clears the library from memory, except the known hosts and the jump hosts in use, which open connections
need to reconnect. While locked, `store` refuses every change (`ErrLocked`), and a server whose key cannot be checked is
refused, never shown as new. Deleting an unlocked vault writes the hosts back to plain files; deleting a locked one
deletes them. Session log file names still contain host labels.

### Export and import (`internal/backup`, `api_backup.go`, `BackupModal.svelte`)
One file (`.sshivo`) encrypted with its own password (Argon2id with fixed cost, XChaCha20-Poly1305) holds the library,
settings, themes and, decrypted from the vault, keys, passwords and cloud credentials. Import also accepts a plain
`data.json`. It only adds: items with a known id are skipped, and it never adds a second key of the same type for a server
that is already trusted. Secrets need an open vault. "Remember" and the default shell are not taken over. Anything new
that is stored should be added to `backup.Payload`.

### Updates (`internal/update`, `api_update.go`)
Automatic checks are at least 12 h apart (two a day) and counted before asking; manual ones are unlimited. Pre-releases
count. A release is used only if it is newer and has both the file for this system and `SHA256SUMS.txt`; only GitHub
hosts are allowed, and the file is verified after the download and again right before installing. Installing happens in
`shutdown`, so it never interrupts anything; after two failed tries only the user can start it. Windows runs the setup
with `/UPDATE=1` (it waits for the app to close), Linux swaps the binary, macOS the bundle. Development builds and copies
that were not installed never update themselves. Releases are not signed yet: whoever controls the GitHub account or the
workflow can ship an update.

### Security / memory (`internal/secmem`)
- Windows: `VirtualAlloc` + `VirtualLock`, `CryptProtectMemory` (same process) re-encrypts the DEK between uses.
  Linux/macOS: `mmap` + `mlock`, Linux `MADV_DONTDUMP` and `prctl(PR_SET_DUMPABLE, 0)`. Other: plain heap fallback.
- `Harden()` (Windows) sets the process DACL: deny other processes `VM_READ | VM_WRITE | VM_OPERATION | CREATE_THREAD`,
  allow the rest. It must keep an **allow** entry, otherwise even terminate/Task Manager is denied (this happened once
  and needed a manual DACL reset to kill the test instance). Verified: memory access denied, terminate allowed,
  WebView2 children alive. Administrators with the debug privilege can bypass it.
- Known limit: parsed SSH keys and the passwords handed to `crypto/ssh` live in ordinary heap memory briefly.

### FIDO2 (`internal/fido`, `internal/sshx/sk.go`, `api_fido.go`)
Windows only. The four DLLs (`fido2`, `cbor`, `crypto-56`, `zlib1`) are gzipped in `internal/fido/native/`, checked
against hard-coded SHA-256 values, extracted to `<data dir>/native/<hash12>/` and loaded with
`LoadLibraryEx(LOAD_WITH_ALTERED_SEARCH_PATH)`; calls go through `syscall.SyscallN`. Licences are in
`THIRD_PARTY_NOTICES.md`. Other platforms use stubs that return `ErrUnsupported` (use ssh-agent there).
The UI shows a touch overlay from the `fido:wait` event; `CancelSecurityKey` aborts.

### Themes and fonts (`internal/themes`, `frontend/src/lib/theme.ts`)
- Theme JSON: `{ base, colors{window,panel,surface,surface_hover,surface_active,outline,text,secondary,dim,accent,
  accent_hover,on_accent,danger,warning,success,overlay,shadow,tint}, terminal{background,foreground,cursor,
  cursorAccent,selection,ansi[16]}, fonts{ui,terminal,uiSize,terminalSize} }`. Everything is optional and falls back
  to the base. Colours are `#RRGGBB` or `#RRGGBBAA`. Limits: 64 KiB per file, 128 files, no symlinks.
- Samples (embedded, written once, never overwritten; tracked by `.installed-themes`): Ember, Daylight, Gruvbox,
  Gruvbox Light, Nord, Rose Pine, Rose Pine Dawn, Tokyo Night, Catppuccin Mocha, Neon Black (pure black UI and terminal, neon ANSI). Terminal background defaults to the theme's `panel` colour unless `terminal.background` is set.
- Fonts: ttf/otf/woff/woff2 up to 32 MB, 64 files, served at `/_fonts/<file>` and loaded with `@font-face`.
- A file watcher (250 ms debounce) emits `themes:changed`; the UI also has a reload button.
- Settings pick theme: `system` (uses `lightTheme`/`darkTheme` pair), `dark`, `light` or `custom` (`customTheme`).

### Frontend state
One `$state` object `app` in `store.svelte.ts` holds everything (hosts, settings, vault status, tabs, dialogs…).
Tabs are `TermTab` (a tree of split `Leaf`/`Split` panes) or `SftpTab`; all stay mounted and are shown/hidden.
`refresh()` reloads state from `GetState()` after any mutation.

## What is and is not tested

Tested: unit tests for vault (create/unlock/recovery/tamper/old format/no plaintext on disk), secmem (including
nested `Use`), fido (DLL load, software-authenticator signing checked with `x/crypto`'s own sk verification), sshx
(sk key parsing/signing), the connection pool (`pool_test.go`: one dial shared by many leases, last lease closes it,
`OpenConnections` counts a shared connection once), logins with key files, vault keys, saved and typed passwords and
keyboard-interactive, host key checks, jump hosts, port forwards, SFTP, shells and auto-reconnect (`server_test.go` is a
full SSH server inside the tests), the store, themes and fonts, cloud imports against faked replies; `go vet` clean for Windows, Linux and macOS targets; frontend builds; the exe launches,
shows the window, creates its data dir, and hardening behaves as described.

**Never tested** (say so when reporting): connecting to a real SSH server (only the in-process test server), the
drop-upload working-directory detection against a real Linux server (the owner confirmed drops work), the quit dialog
beyond the owner's check, SFTP, port forwards, jump hosts and auto-reconnect outside the in-process test server, serial
ports, the real cloud APIs (DigitalOcean/AWS/Azure), a real FIDO2 hardware key, using the app on
Linux or macOS (CI only launches it), the UI flows by hand beyond launch (no interactive UI test harness exists), and the USB recovery flow with a
physical removable drive. Frontend tests cover `api.ts`, `theme.ts` and the tab, pane, vault and drop logic in
`store.svelte.ts`, not the components.

## Known issues / cleanups

- The main JS bundle is ~750 kB; code splitting is not done.
