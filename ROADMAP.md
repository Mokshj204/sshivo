# Roadmap

Planned work, roughly in priority order. Nothing under "Planned" is built yet.
Status for the whole project: **test build**. Vault format changes may break old data, and the app has never been
tried against a real SSH server or a real hardware key (see CLAUDE.md, "What is and is not tested").

## Planned

### Real-world testing and hardening (before anyone relies on it)
- Run against real OpenSSH servers: password, key, agent, jump host, keyboard-interactive, forwards, SFTP, reconnect.
- Test FIDO2 with real hardware (YubiKey etc.), including PIN and touch timeouts.
- Run and test on Linux and macOS (only `go vet` for those targets has been done so far).
- Independent review of the vault and the memory protection before treating it as production ready.

### Sync to a server
- A backend that stores the encrypted vault and host list so several devices can share them.
- Client-side encryption only: the server never sees the master password or the data key.
- Conflict handling, device list/revocation, optional team sharing.
- Builds on vault v2 (the data key and slots are already separate from the password).

### Mobile apps
- **Android app** and **iOS app**, sharing the vault format and sync backend with the desktop app.
- Needs a decision on the stack (native, Flutter, or Go core via gomobile) when this starts.

### Smaller items
- Recovery key protected by a FIDO2 `hmac-secret` credential, so a plugged-in token is enough.
- Import resident keys from a token (`ssh-keygen -K` equivalent).
- Mosh (not planned, listed so it is not forgotten).
- Pick the real app name and replace the placeholder "sshivo" (module name, window title, data dir, exe name).

## Done

- Windows FIDO2 / OpenSSH `sk` keys through embedded libfido2 (tested with a software authenticator only).
- Vault v2: random data key wrapped by a password slot and an optional recovery slot, every secret also sealed
  on its own; old v1 vaults are not migrated (test build, reset instead).
- USB recovery key: create, save to a removable drive or folder, recover from the unlock screen, replace, remove.
- Secrets in memory: data key held in locked memory and re-encrypted between uses on Windows (CryptProtectMemory),
  mlock + no core dump on Linux/macOS, process hardening against other processes reading memory.
  Limits: malware running as an administrator can still get around it, and `golang.org/x/crypto/ssh` keeps parsed
  keys in normal heap memory while a connection signs.
