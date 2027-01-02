# Contributing to SSHivo

Thanks for helping. SSHivo is still a test build, so bug reports and testing on real servers are as useful as code.

## Reporting a bug

Open an [issue](https://github.com/Mokshj204/sshivo/issues) with:

- your system and the SSHivo version (Settings shows it)
- what you did, what you expected and what happened
- the kind of server, if it is about a connection

Remove host names, user names, keys and passwords from logs and screenshots first.

**Security problems:** do not put the details in a public issue. Open one that only says you found a security problem
and ask for a private way to send the details.

## Before you write code

- For anything bigger than a small fix, open an issue first so we can agree on the approach.
- [ROADMAP.md](ROADMAP.md) lists what is planned. Mosh is not planned, and sync and mobile apps are not being built yet.
- [CLAUDE.md](CLAUDE.md) explains the project layout and how the parts work together. It is useful for people too.

## Setting up

You need Go 1.27, Node.js and the Wails command line tool:

    go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
    wails dev      # live development
    wails build    # build/bin/

On Linux, also install `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`, and add `-tags webkit2_41` to the Wails commands.

Builds you make yourself are development builds. They keep their data in a separate `sshivo-dev` folder and show
"(dev)" in the title, so they do not touch an installed SSHivo. They do still use your real `~/.ssh` keys and config.

## Rules for changes

- **No cgo in our own code.** The Windows build must work without a C compiler.
- **Keep other systems compiling.** Put system-specific code in files for that system, with a fallback for the rest.
- **No `any` in TypeScript**, and no `!` to silence null checks. ESLint enforces this. Use `unknown` and check the value.
- **Calls to Go are typed.** When you add or change an exported `App` method, update `frontend/src/lib/backend.ts` too;
  the type check fails until it matches.
- **Do not forget promises.** Await them, or write `void f()` if you really do not wait. Errors nobody catches are shown to
  the user as a message.
- **In Go**, check errors, compare them with `errors.Is`/`errors.As`, and do not use type assertions that can panic.
- **Never trust names from a server.** Write downloads through `os.Root`, as `download.go` does, so a hostile server cannot
  reach files outside the chosen folder. Read files the user picks with `paths.ReadSmall`.
- **No warnings.** The checks fail on any. If one is wrong, silence that line only and say why:
  `//nolint:gosec // the reason`.
- **Secrets:** never log them or write them to disk unencrypted. Keep them as `[]byte` and wipe them after use.
- **Per-machine storage:** use `paths.Root()` and `paths.AppID()`, so dev and release data stay apart.
- **Colours** come from the theme's CSS variables. Do not hard-code them in components.
- **Do not copy** code, branding or colours from Termius or other closed-source apps.
- **Generated files:** do not edit `frontend/wailsjs/` by hand. Run `wails generate module` after adding or changing an
  exported `App` method, and commit the result.
- **New or upgraded dependencies:** use a licence compatible with Apache-2.0 and update
  [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) with its full licence text.
- **Keep the docs true.** If you change behaviour, commands or structure, update README.md and CLAUDE.md as well.

## Before you open a pull request

Build once first (`frontend/dist` must exist), then run:

    gofmt -w .
    go vet ./...
    go test ./...
    cd frontend
    npm run format       # Prettier
    npm run lint         # ESLint
    npm run check        # types; must report 0 errors and 0 warnings
    npm test

GitHub runs these on every pull request, on Windows, Linux and macOS, together with
[golangci-lint](https://golangci-lint.run) (`.golangci.yml`), a build of the app, and checks that `go.mod`, the generated
bindings and the third-party licence list are up to date. A maintainer may have to start the first run for a new
contributor.

Add a test when you fix a bug or add logic. `internal/sshx/server_test.go` has an SSH server that runs inside the tests,
with logins, a shell, SFTP and port forwarding, so SSH changes can be tested without a real server. Frontend tests sit
next to the code as `*.test.ts`. They do not cover how the app looks, so try UI changes by hand as well.

In the pull request:

- keep it to one topic
- say what changed and why, and link the issue
- say what you tested, on which system, and what you could not test
- add a screenshot for visible UI changes

Releases are made by the maintainer, so leave version numbers and tags alone.

## Licence

SSHivo is licensed under [Apache-2.0](LICENSE). By contributing, you agree that your contribution is under the same
licence.
