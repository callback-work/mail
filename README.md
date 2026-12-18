# Callback mail

The local mail helper of [Callback](../callback-web): reads the user's mailbox over IMAP for the Callback
extension, so Callback can follow employers' letters without a server. Windows, macOS and Linux.

- **Read-only.** The inbox is opened read-only and letters are fetched with `BODY.PEEK`: nothing is marked read.
- **The password stays on the computer.** An app password, kept in the system's store: Keychain, Windows
  Credential Manager or Secret Service. The helper's own file lists only the addresses.
- **Only the extension.** Chrome starts the helper for the Callback extension alone
  (`allowed_origins`, the extension's fixed ID).

## Install

On macOS and Linux, in a terminal (a file fetched by `curl` isn't held back by Gatekeeper):

```sh
curl -fsSL https://github.com/callback-work/callback-mail/releases/latest/download/callback-mail-darwin-arm64.tar.gz | tar -xz && ./callback-mail
```

with `darwin-amd64`, `linux-amd64` or `linux-arm64` for other machines. On Windows, run
`callback-mail-windows-amd64.exe` once. The program copies itself to

| System  | Folder |
|---------|--------|
| macOS   | `~/Library/Application Support/Callback` |
| Windows | `%AppData%\Callback` |
| Linux   | `~/.config/Callback` |

and registers itself for Chrome, Chromium, Edge, Brave, Yandex Browser and Vivaldi (a file in each browser's
`NativeMessagingHosts`, on Windows a key under `HKCU`). No admin rights. `callback-mail uninstall` removes it
all, the saved passwords too.

## Mail services

Gmail, Yandex, Mail.ru, iCloud, Rambler and Yahoo by the address; any other with its IMAP host. Each needs an
app password and IMAP turned on in the mailbox's settings. Outlook and Hotmail don't let IMAP in with a password.

## Protocol

Chrome native messaging: one JSON request per run, one JSON answer.

| Request | Answer |
|---------|--------|
| `{type: "ping"}` | `{ok, version, accounts: [address]}` |
| `{type: "login", address, password, host?}` | `{ok, address, host}`; checked against the server before it's kept |
| `{type: "logout", address}` | `{ok}` |
| `{type: "fetch", address, after?: {validity, uid}, sinceDays?, limit?}` | `{ok, letters, cursor, more, remaining}`: up to 20 letters after the cursor, text cut to 8 000 characters |
| `{type: "get", address, id}` | `{ok, letter}`: the letter with this Message-ID, whole, with its HTML |

A failure is `{error: code}`: `auth`, `connect`, `host`, `outlook`, `keyring`, `noAccount`, `mailbox`,
`server`, `gone`, `request`, `tooBig`, `internal`. A letter without a Message-ID gets the id
`uid:<uidvalidity>:<uid>`.

## Layout

| Package | Role |
|---------|------|
| `cmd/callback-mail` | Entry point: install, uninstall, or serve Chrome |
| `internal/host` | Native messaging framing |
| `internal/service` | Requests, answers and error codes |
| `internal/mailbox` | IMAP session and letter parsing |
| `internal/accounts` | Mailbox list and the system's secret store |
| `internal/provider` | IMAP host by address |
| `internal/plaintext` | HTML to text |
| `internal/messages` | The few texts the user sees, in the system's language |
| `internal/install` | Browser registration per system |

## Develop

```sh
make tidy
make test
make lint
make build
```

CI tests on macOS, Windows and Linux and runs golangci-lint. A `v*` tag releases binaries for all three
systems on x64 and ARM through GoReleaser.
