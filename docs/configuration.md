# Settings

Everything that belongs to the server is set with environment variables. Each user has settings of their own in Scrinium.

- **With Docker,** they go into the file `.env` next to `compose.yaml`, such as `SCRINIUM_LOG_LEVEL=debug`. Then run `docker compose up -d`.
  [`.env.example`](../deploy/.env.example) has those to look at first. What is written in `compose.yaml` itself stays as it is there:
  the key, the backup directory and the address of Radicale.
- **With Podman,** they go into `~/.config/containers/systemd/scrinium.container`, such as `Environment=SCRINIUM_LOG_LEVEL=debug`.
  Then run `systemctl --user daemon-reload` and `systemctl --user restart scrinium-pod`.

If a setting is wrong, Scrinium does not start, and its log says why.

| Variable | Default | Meaning |
|----------|---------|---------|
| `SCRINIUM_LISTEN` | `:8080` | HTTP listen address |
| `SCRINIUM_DATA_DIR` | `/data` | Database and cache directory (back this up, and the calendar and contacts server, see [Backup](backup.md)) |
| `SCRINIUM_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `SCRINIUM_MAX_UPLOAD_MB` | `25` | Limit for all attachments of a message together, 1 to 200. Many mail servers accept no more than 25 |
| `SCRINIUM_TRUSTED_PROXIES` | | Comma-separated addresses or networks whose `X-Forwarded-For` header is believed |
| `SCRINIUM_SECRET_KEY_FILE` | | File with the key that encrypts stored passwords, made with `scrinium keygen`. Without it, no accounts can be added |
| `SCRINIUM_DAV_URL` | | Address of the built-in calendar and contacts server as Scrinium reaches it, such as `http://localhost:5232`, see [Calendar and contacts](calendar.md). Without it, users can still add the calendars and contacts of other servers |
| `SCRINIUM_BACKUP_DIR` | | Directory in which Scrinium stores a copy of its database every night, see [Backup](backup.md). Without it there are none |
| `SCRINIUM_BACKUP_KEEP` | `7` | How many of them stay, 1 to 366 |
| `SCRINIUM_MIN_SYNC_MINUTES` | `1` | The shortest time between two looks at a mail or calendar server that users can choose under "Advanced": 1, 2, 5, 15, 30 or 60 minutes. Whoever has chosen less gets this. New mail in the inbox does not wait for it if the mail server can announce it |
| `SCRINIUM_INSECURE_COOKIES` | `0` | `1` allows the session cookie over plain HTTP; local development only |
| `SCRINIUM_PUBLIC_URL` | | Address users open, such as `https://mail.example.org`. Needed for signing in with Google or Microsoft, and for inviting users. Passkeys belong to its domain: after changing it, they have to be added again. Push services see it as the sender of notifications; without it, they see the address the browser used |
| `SCRINIUM_GOOGLE_CLIENT_ID` | | OAuth client for signing in with Google, see [Signing in with Google and Microsoft](oauth.md) |
| `SCRINIUM_GOOGLE_CLIENT_SECRET_FILE` | | File with the secret of that client |
| `SCRINIUM_MICROSOFT_CLIENT_ID` | | OAuth client for signing in with Microsoft, see [Signing in with Google and Microsoft](oauth.md) |
| `SCRINIUM_MICROSOFT_CLIENT_SECRET_FILE` | | File with the secret of that client. Without one, users sign in with a code, and `SCRINIUM_PUBLIC_URL` is not needed for it |
| `SCRINIUM_MICROSOFT_TENANT` | `common` | Who can sign in: `common`, `consumers` (personal accounts), `organizations` (work and school) or the id of a directory |

## Only with Docker Compose

`compose.yaml` and the files next to it read these from `.env`. Scrinium itself does not know them.

| Variable | Default | Meaning |
|----------|---------|---------|
| `SCRINIUM_IMAGE` | `ghcr.io/juggle55/scrinium:latest` | Another [version](install.md#versions) |
| `SCRINIUM_PORT` | `8080` | The port on this computer |
| `RADICALE_PORT` | `5232` | The port of Radicale on this computer, for phones and desktop programs |
| `SCRINIUM_DOMAIN` | | With `compose.caddy.yaml`: the domain that leads to this computer |
| `SCRINIUM_NETWORK` | `10.231.64` | With `compose.caddy.yaml`: the first three numbers of its network, if they are in use already |
| `CADDY_HTTP_PORT` | `80` | With `compose.caddy.yaml`: its port on this computer. To get a certificate, 80 or 443 has to be reachable from the internet |
| `CADDY_HTTPS_PORT` | `443` | The same for HTTPS |
