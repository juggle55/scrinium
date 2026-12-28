# Reverse proxy and HTTPS

Scrinium only listens on `127.0.0.1:8080`. To use it from other computers and phones, put a reverse proxy with HTTPS in front.
Without HTTPS, nobody can log in from another device.

- [With Caddy from this repository](#with-caddy-from-this-repository)
- [With a proxy of your own](#with-a-proxy-of-your-own)
- [For phones and desktop programs](#for-phones-and-desktop-programs)

## With Caddy from this repository

With Docker, [`compose.caddy.yaml`](../deploy/compose.caddy.yaml) adds Caddy, which gets a certificate for your domain by itself and does all that is
listed below. You need a domain that leads to your server, and the ports 80 and 443 have to be reachable from the internet. In the
folder with `compose.yaml`:

```sh
curl -O https://raw.githubusercontent.com/juggle55/scrinium/main/deploy/compose.caddy.yaml
curl -O https://raw.githubusercontent.com/juggle55/scrinium/main/deploy/Caddyfile
```

In `.env`:

```ini
COMPOSE_FILE=compose.yaml:compose.caddy.yaml
SCRINIUM_DOMAIN=mail.example.org
```

Then run `docker compose down` once, because the network changes, and `docker compose up -d`.

## With a proxy of your own

- **TLS is required.** The session cookie is only sent over HTTPS, and browsers install Scrinium
  as an app only then.
- **Pass the `Host` header through unchanged.** Scrinium compares it with the
  browser's `Origin` header to block cross-site requests; if they differ,
  logging in fails with status 403. Caddy and Traefik do this by default,
  nginx needs `proxy_set_header Host $http_host;`.
- **Enable HTTP/2.** Every open tab keeps a connection for live updates, and
  browsers allow only six per site with HTTP/1.1.
- **Set `SCRINIUM_TRUSTED_PROXIES`** to the proxy's address and have the proxy
  send `X-Forwarded-For` (nginx:
  `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`). Failed
  logins are slowed down per user name and per client address. Without this
  setting all clients share the proxy's address, so one attacker can delay
  logins for everyone by up to 15 minutes. The address to enter is the one
  Scrinium sees, which with containers is often not the proxy's own: log in
  with a wrong password and look for `msg="failed login" ip=...` in the log. With rootless Docker or Podman, the proxy in a container may see
  the same address for everyone, too.
- **Allow large requests.** Attachments are uploaded one by one, up to the
  limit `SCRINIUM_MAX_UPLOAD_MB`. nginx refuses more than 1 MB by default and needs
  `client_max_body_size 30m;`.

## For phones and desktop programs

Calendar apps on phones talk to Radicale directly, through the same proxy. [calendar.md](calendar.md#phones-and-desktop-programs) has the lines for
Caddy and nginx.
