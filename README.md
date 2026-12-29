<h1 align="center">gopaste</h1>

<p align="center">
  Share passwords, keys and files through links that destroy themselves.<br>
  End-to-end encrypted, kept in Redis, self-hosted.
</p>

<p align="center">
  <a href="https://github.com/dbaio/gopaste/stargazers"><img alt="GitHub stars" src="https://img.shields.io/github/stars/dbaio/gopaste?style=flat&logo=github"></a>
  <a href="https://github.com/dbaio/gopaste/forks"><img alt="GitHub forks" src="https://img.shields.io/github/forks/dbaio/gopaste?style=flat&logo=github"></a>
  <a href="https://github.com/dbaio/gopaste/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/dbaio/gopaste/actions/workflows/ci.yml/badge.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/dbaio/gopaste"></a>
  <a href="LICENSE"><img alt="License: BSD-2-Clause" src="https://img.shields.io/badge/license-BSD--2--Clause-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/dbaio/gopaste">⭐ Star</a> ·
  <a href="https://github.com/dbaio/gopaste/fork">Fork</a> ·
  <a href="https://github.com/dbaio/gopaste/issues/new">Report an issue</a> ·
  <a href="#quick-start">Self-host</a>
</p>

<p align="center">
  <img src="docs/screenshot.png" alt="gopaste's form for sharing a secret: a text box, attachments, expiry, views, password and description" width="800">
</p>

Paste a secret, pick how long it lives and how many times it can be opened,
and send the link. The text and files are encrypted in the browser before
they leave it; the key travels inside the link, after the `#`, which browsers
never send to a server. The server keeps ciphertext it cannot read, and erases
it when the link is used up or expires.

For the database password a colleague needs, the API key for a vendor, the
`.env` for a new machine: things that should not sit forever in a chat
history. In the spirit of [Bitwarden Send](https://bitwarden.com/products/send/),
[PrivateBin](https://privatebin.info), [Yopass](https://yopass.se) and
[Password Pusher](https://pwpush.com): a single Go binary with the UI
embedded, and Redis.

## Contents

- [Quick start](#quick-start)
- [Features](#features)
- [How secrets are kept](#how-secrets-are-kept)
- [Configuration](#configuration)
- [Hosting](#hosting): HTTPS with Caddy or nginx, internal networks
- [Command line](#command-line)
- [API](#api)
- [Development](#development)
- [License](#license)

## Quick start

```sh
docker compose up -d
open http://localhost:8080
```

Browsers only offer encryption on `https://` pages and on `localhost`. To
use it from other machines, put it behind HTTPS: see [Hosting](#hosting).

## Features

- **End-to-end encryption**: AES-256-GCM in the browser (Web Crypto). The
  server and Redis only ever hold ciphertext; text, file names and contents,
  keys and passwords never reach them.
- **Expires fast**: 5 minutes, 1 hour, 8 hours, 1 day or 7 days (up to
  `MAX_TTL`), 1 hour unless the sender picks otherwise.
- **Burn after reading**: open once by default, or up to `MAX_VIEWS` times.
  The last view erases the ciphertext at once.
- **Link previews can't burn it**: loading the page uses nothing up, only the
  *Reveal* button does. Slack, Teams and mail scanners that fetch links to
  preview or check them leave the secret alone.
- **Password**, as a second lock: with one, the link alone opens nothing. After
  `MAX_PASSWORD_ATTEMPTS` wrong ones (5) the secret is destroyed. The form
  makes up a strong one (16 characters, about 93 bits) when the *Require a
  password* switch is turned on.
- **Files**: up to 3 of 1 MB each (configurable), encrypted like the text.
  Drop them on the form or paste a screenshot. They are always downloaded,
  never rendered.
- **A message ready for the chat**: the sender copies, in one click, a
  message with what was shared (an optional description that stays in the
  browser), the link, the password (or not: a switch leaves it out to send
  separately), when it expires, and what the recipient should do once it is
  read.
- **Recipients can delete it**: a secret that can be opened more than once
  can be deleted by whoever opened it, right after copying it, rather than
  wait for it to expire. It takes the same proofs as opening it, and a wrong
  password counts as a try.
- **Tells you what happened**: a link that was already opened says when, and
  from which IP address and browser (unless `VIEW_LOG=off`), so a recipient
  who did not open it knows someone else did. A link destroyed by
  wrong passwords, or deleted by its sender or a recipient, says so too.
- **Senders keep track**: *Your recent links* lists the links a browser made,
  whether and when they were opened (and from which IP address and browser,
  unless `VIEW_LOG=off`), who deleted them, and deletes them early. While a
  secret can still be opened, its link, password and message can be copied
  again from there; see [Links kept in the browser](#links-kept-in-the-browser).
- **Hidden until clicked** by default, for recipients whose screen may be
  shared; the sender can turn it off.
- **English and Brazilian Portuguese**, following the browser's language, or
  picked in the menu.
- **Network rules**: `ALLOWED_NETWORKS` limits who reaches the app at all,
  `CREATE_NETWORKS` who may create secrets (e.g. only from the office and the
  VPN, while partners can still open links sent to them).
- **Command line**: `gopaste send` and `gopaste open`, with the same
  encryption, for terminals and scripts.
- **Says where its code is**: every page links to this repository, with the
  license and the version the server runs, so whoever receives a link can
  read what encrypts it.
- **Safe defaults**: strict CSP (the page runs only its own scripts and talks
  to no other server), no referrers, no framing, no indexing, rate limits,
  cross-origin writes refused, distroless non-root read-only container.

## How secrets are kept

The link is `https://paste.example.com/s/<id>#<seed>`. The seed is 32 random
bytes. From it, and from the password when there is one, the browser derives:

```
pw     = PBKDF2-HMAC-SHA256(NFC(password), salt = seed, 600 000 rounds)
key    = HKDF-SHA256(seed ‖ pw, info "gopaste/v1 encryption")    AES-256-GCM
access = HKDF-SHA256(seed, info "gopaste/v1 access")              proves the link
proof  = HKDF-SHA256(pw, info "gopaste/v1 password")              proves the password
```

(`seed` alone where there is no password.) The text and the file names and
types go in a JSON *manifest*, padded with spaces to a multiple of 256 bytes
so the length of a short password doesn't show. The manifest and each file
are sealed separately: a random 12-byte nonce, then the ciphertext and tag,
with their role (`gopaste/v1 manifest`, `gopaste/v1 file 0`…) as additional
data, so they can't be swapped around.

The server stores the blobs and SHA-256 of `access` and `proof`, and asks for
both before it hands anything out. So the ID in an address, as it appears in
a proxy log or a browser history stripped of its fragment, opens nothing,
burns nothing, and doesn't even tell that the secret exists. Checking the
proofs, counting the view, counting a wrong password and erasing happen in
one Lua script, atomically.

What an attacker gets:

| They have | They get |
| --- | --- |
| The ID only (logs) | Nothing: every call answers 404 |
| A copy of Redis | Ciphertext, sizes, expiry. No key: the seed never reaches the server |
| An old link and an old copy of Redis's files (`REDIS_PERSIST=yes`) | A secret already opened or deleted, if it had no password: its ciphertext stays in the append-only file and in backups. Off by default |
| The link, no password | `MAX_PASSWORD_ATTEMPTS` online guesses, then the secret is gone |
| The link and a copy of Redis | An offline guess costs 600 000 PBKDF2 rounds |
| The link and the password | The secret, if nobody opened it before them; and then the recipient finds out |
| The sender's unlocked browser | The links (and passwords) it remembers, while they can still be opened |

And what it can't help with: whoever has the whole link (and the password)
can open the secret, so treat the link as the secret. The browser runs the
code the server sends; it is the same for everyone and is in this repository.

### Links kept in the browser

So that a sender can copy a link again, *Your recent links* keeps each one,
its password and its description in the browser's `localStorage`, never on
the server. That puts them within reach of whoever gets at that browser (an
unlocked computer, a malicious extension) for as long as the secret can be
opened, which is why:

- a link and its password are erased as soon as the secret is used up,
  deleted (by anyone) or expires: the list checks every 20 seconds and on
  focus, and erases expired ones on the second;
- *Remember my links* in the menu turns it off, and erases what was kept, for
  shared computers;
- the exposure is bounded by the secret's lifetime (at most `MAX_TTL`), and
  whoever was meant to read it learns if someone opened it first.

Encrypting that storage with a key kept next to it in the same browser would
not change who can read it, so it isn't done.

Every page explains this in plain words at `/security`, from the server's own
settings: link it to whoever reviews tools for your security team.

`internal/seal` (Go) and `web/src/lib/crypto.ts` (browser) implement the
scheme. Test vectors in `internal/seal/testdata/vectors.json` are checked by
both: the CI fails if they ever disagree by one byte.

### What Redis holds

```
paste:{id}        HASH  status, created, expires, max_views, views, failures,
                        files, size, deleted_by, the hashes of the access,
                        password and manage keys, and while it is active its blobs:
                        m (the manifest), f0, f1… (the files)
paste:{id}:views  LIST  {at, ip, user_agent} per view, for the sender
                        (and the last one for the link, once burned)
paste:rl:…        rate-limit counters, a minute each
```

Both keys expire with the secret. When it burns, is deleted or is locked,
the blobs go at once and the rest stays until the expiry, so its link can
say what happened.

The Compose file runs Redis with `noeviction`: when it is full, new secrets
are refused with 507, rather than pending ones silently dropped.

It also runs Redis in memory only: nothing is written to disk, so once a
secret is opened, deleted or expired it is gone for good. A restart of Redis
(not of the app) loses the secrets still pending; their senders send them
again. `REDIS_PERSIST=yes` turns on Redis's append-only file, so they survive
restarts, at a price: the file records every write, so the ciphertext of a
secret that was opened or deleted stays in it until Redis rewrites the file
(once it has doubled in size, which can take long on a quiet server), and in
every backup of the volume for as long as backups are kept. With its link,
which lives on in a chat's history, that copy opens the secret again unless it
had a password. If you keep it on disk, keep the volume out of backups, or
set `DEFAULT_PASSWORD=on`. A managed Redis has its own snapshot settings: the
same applies.

## Configuration

Everything is set through environment variables. With Docker Compose, put
overrides in a `.env` file next to `docker-compose.yml` (see [`.env.example`](.env.example)).

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | Host port (Compose only); `127.0.0.1:8080` to accept local connections only. |
| `PUBLIC_URL` | browser origin | Base URL of links, e.g. `https://paste.example.com`. |
| `APP_NAME` | `gopaste` | Name shown in the pages, their titles and link previews in chat apps (e.g. `Send`). The command line, image and protocol keep the name gopaste. |
| `DOWNLOAD_URL` | GitHub's latest release | Where the `/cli` page tells people to download the command line from: a folder holding `gopaste_<os>_<arch>.tar.gz`, e.g. an internal mirror. `off` leaves only `go install`. |
| `MAX_TTL` | `7d` | The longest a link may work (`30m`, `12h`, `7d`…). |
| `MAX_VIEWS` | `100` | The most views a sender may allow. |
| `DEFAULT_TTL` | `1h` | The expiry a new secret starts with, up to `MAX_TTL`. |
| `DEFAULT_VIEWS` | `1` | The views it starts with, up to `MAX_VIEWS`. |
| `DEFAULT_PASSWORD` | `off` | Whether *Require a password* starts on (with a strong one made up). |
| `DEFAULT_HIDE_TEXT` | `on` | Whether *Hide the text until the recipient clicks Show* starts on. |
| `MAX_TEXT_SIZE` | `512KB` | Text per secret. |
| `MAX_FILE_SIZE` | `1MB` | Each attached file. |
| `MAX_FILES` | `3` | Files per secret; `0` turns attachments off. |
| `MAX_PASSWORD_ATTEMPTS` | `5` | Wrong passwords before a secret is destroyed; `0` = no limit. |
| `VIEW_LOG` | `on` | Show senders the IP address and browser of each view, and whoever has a used-up link those of its last view; `off` keeps only the time. |
| `ALLOWED_NETWORKS` | anyone | Who may reach the app: CIDRs or addresses, comma separated. `/healthz` stays open. |
| `CREATE_NETWORKS` | anyone | Who may create secrets. Links open from anywhere `ALLOWED_NETWORKS` lets in. |
| `RATE_LIMIT` | `300` | API calls per minute per client IP; `0` = unlimited. |
| `CREATE_RATE_LIMIT` | `30` | New secrets per minute per client IP. |
| `TRUST_PROXY` | `false` | Trust `X-Forwarded-For` from reverse proxies: `true` (one) or their number. Needed for the network rules behind a proxy. |
| `REDIS_URL` | `redis://localhost:6379/0` | Set by Compose. `rediss://` for TLS. |
| `REDIS_MAXMEMORY` | `256mb` | Compose only: Redis memory. A secret takes at most `MAX_TEXT_SIZE + MAX_FILES × MAX_FILE_SIZE`. |
| `REDIS_PERSIST` | `no` | Compose only: `yes` keeps Redis on disk, so pending secrets survive its restarts, but destroyed ones linger in its files and backups (see [What Redis holds](#what-redis-holds)). |
| `LISTEN_ADDR` | `:8080` | Address the server listens on. |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `text` | `debug`…`error`; `text` or `json`. |

## Hosting

The pages must be served over HTTPS: browsers only offer the Web Crypto API on
secure pages (and on `http://localhost`). Over plain HTTP the app says so
instead of showing the form.

### Caddy

[`deploy/caddy`](deploy/caddy) adds Caddy in front of the app. In `.env`:

```sh
COMPOSE_FILE=docker-compose.yml:deploy/caddy/compose.yml
DOMAIN=paste.example.com
```

then `docker compose up -d`. With a public DNS name, Caddy gets a Let's
Encrypt certificate by itself. For a name only the internal network knows,
uncomment `tls internal` in the [Caddyfile](deploy/caddy/Caddyfile): Caddy
signs with its own CA, whose root certificate the company's machines must
trust (the Caddyfile says how to copy it out). Or point `tls` at a certificate
from the company's CA.

### nginx

[`deploy/nginx/gopaste.conf`](deploy/nginx/gopaste.conf) is a server block
for nginx on the host, with the app published on `127.0.0.1:8080`. It
overwrites `X-Forwarded-For` with the connecting address, so the app's
`TRUST_PROXY=1` can rely on it for `ALLOWED_NETWORKS`.

### Any other reverse proxy

- Set `PUBLIC_URL` to the public address, and `TRUST_PROXY` to the number of
  proxies in front.
- Let request bodies of `MAX_TEXT_SIZE + MAX_FILES × MAX_FILE_SIZE` through,
  plus a little.
- If the app is reachable without going through the proxy, `X-Forwarded-For`
  can be forged: publish it on `127.0.0.1` or an internal network only.

### Only for the company

With the app reachable from the internet but secrets created only from the
office and the VPN (so they can be sent to partners):

```sh
TRUST_PROXY=1
CREATE_NETWORKS=10.0.0.0/8,192.168.0.0/16
```

Fully internal: add `ALLOWED_NETWORKS` with the same networks, or don't
publish it outside at all.

## Command line

The binary is also a client, with the same encryption as the browser. Every
server explains how to install and use it at `/cli` (linked from the menu
and the footer), with its own address in the commands.

Each tag `v*` publishes a GitHub release, built by
[GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`): the binary for
macOS and Linux, on amd64 and arm64, and a `checksums.txt`. The archives have
no version in their names, so the newest is always one URL away:

```sh
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
curl -fsSL "https://github.com/dbaio/gopaste/releases/latest/download/gopaste_${os}_${arch}.tar.gz" | tar -xzf - gopaste
sudo mv gopaste /usr/local/bin/
```

or, with Go: `go install github.com/dbaio/gopaste/cmd/gopaste@latest`. Then:

```sh
export GOPASTE_URL=https://paste.example.com

echo 'hunter2' | gopaste send                      # the server's defaults (DEFAULT_*)
gopaste send -expires 1d -views 3 id_ed25519 .env  # files, flags first
kubectl get secret db -o json | gopaste send -expires 8h -password "$PW"

gopaste open 'https://paste.example.com/s/…#…'    # quote it: # starts a shell comment
gopaste open -o ~/Downloads -password "$PW" '…'
gopaste open -delete '…'                          # then delete it, if views are left
gopaste delete https://paste.example.com/s/<id> <manage-key>   # as its sender
gopaste delete -password "$PW" '…#…'              # as a recipient: the whole link
```

`send` prints the link on stdout and, on stderr, when it expires and the
`gopaste delete` command that destroys it early. `-password` can also come
from `GOPASTE_PASSWORD`, which keeps it out of the shell history and `ps`.
`open` prints the text and saves the files, never overwriting one (`a (2).txt`).
Without `-expires`, `-views` or `-mask`, a secret gets the server's defaults,
as from the form (`DEFAULT_TTL`, `DEFAULT_VIEWS`, `DEFAULT_HIDE_TEXT`):
`-mask=false` shows the text at once, `-mask` hides it until clicked.

## API

Everything is JSON except creating, which is `multipart/form-data` since it
carries binary blobs. The server only ever deals in ciphertext and proofs: a
client must implement [the scheme](#how-secrets-are-kept), as
[`internal/client`](internal/client/client.go) does in Go.

| Method and path | What it does |
| --- | --- |
| `POST /api/secrets` | Creates a secret. Fields: `manifest` (sealed), `file` (sealed, repeated, in the manifest's order), `expires` (seconds), `views`, `access`, `password` (proof, optional); keys and proofs in unpadded base64url. Answers 201 `{id, manage_key, expires_at, max_views, password, files, size}`. |
| `GET /api/secrets/{id}` | Describes a secret, never its content, with `X-Access-Key: <access>`. With `X-Manage-Key: <manage_key>` instead, also `failed_attempts` and `log` (the views). `status` is `active`, `burned`, `deleted` or `locked`; when `burned`, `last_view` is `{at, ip, user_agent}` of the view that used it up, unless `VIEW_LOG=off`. |
| `POST /api/secrets/{id}/open` | `{"access": "…", "password": "…"}`. Uses up a view: 200 `{manifest, files, views, max_views, burned}` (blobs in standard base64); 401 with `password_required` or `attempts_left`; 410 with `state` when it ended. |
| `DELETE /api/secrets/{id}` | For its sender, with `X-Manage-Key`; for a recipient, with `X-Access-Key` and, if it has a password, `X-Password-Proof` (a wrong one counts as a try, and answers 401 like opening). 204, or 410 if it had already ended. `GET` then shows `deleted_by`: `creator` or `recipient`. |
| `GET /api/config` | Limits, and `can_create` for the caller's network. |
| `GET /healthz` | 200 when Redis answers. |

A secret is 404 to anyone without its keys, whether or not it exists.

## Development

Requirements: Go 1.26+, Node 22.18+, and Redis (or Docker).

```sh
make dev-redis    # terminal 1: Redis on :6379
make dev-server   # terminal 2: Go server on :8080
make dev-web      # terminal 3: Vite with hot reload on :5173 (proxies to :8080)

make test         # go test -race ./..., svelte-check, browser crypto vs Go vectors
make build        # bin/gopaste with the UI embedded
```

The development pages are on `localhost`, where browsers allow encryption
over plain HTTP.

If the encryption changes on purpose, regenerate the vectors with
`go test ./internal/seal -update`, and make `web/src/lib/crypto.ts` pass
`npm test` again.

### Layout

```
cmd/gopaste/        entry point: the server, and send / open / delete / healthcheck
internal/config/    environment configuration
internal/seal/      the encryption scheme in Go, with the shared test vectors
internal/client/    sending and opening secrets over the API (CLI, tests)
internal/store/     Redis storage: atomic Lua scripts, hash-tagged keys, rate limiting
internal/server/    JSON API, network rules, security headers, embedded static files
web/                Svelte 5 + TypeScript + Vite UI, embedded via go:embed
web/src/lib/crypto.ts  the encryption scheme in the browser
web/src/lib/i18n.svelte.ts  the words of the pages, in English and Portuguese
deploy/             Caddy and nginx in front, with HTTPS
```

## License

[BSD 2-Clause](LICENSE).
