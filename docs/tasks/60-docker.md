# 60 · Running it with Docker

Scrinium is made for Podman and Quadlet. Docker gets the same place: whoever has only Docker, on a server, a NAS
or a computer, gets it running with one file and three commands.

Needs task 59. Read "Pod layout", "Security" and "Backup" in `docs/architecture.md`, all of `deploy/`, and
`docs/backup.md` first.

## What there will be

- **`deploy/compose.yaml`:** Scrinium and Radicale, in the format of today (no `version:`), for
  `docker compose` and for `podman compose`. The same as the Quadlet units: fixed version of Radicale, volumes,
  ports only on `127.0.0.1`, read-only root, no capabilities, `no-new-privileges`, health check, restart. In a network
  of its own Radicale is `http://radicale:5232`, not `localhost`.
- **The key as a file secret,** never as an environment variable and never in the image. `keygen` makes it, and
  nobody else on the computer can read it. The user in the container (65532) has to be able to read it: check that
  with Docker as root, rootless Docker and Podman.
- **For mail only:** without Radicale, with a profile or a short second file. Choose what is easier to explain.
- **A reverse proxy as an example,** `deploy/compose.caddy.yaml`: Caddy with a certificate of its own, the `Host` header,
  HTTP/2, and `SCRINIUM_TRUSTED_PROXIES` set right. It is optional.
- **`.env.example`** with the few settings that everyone has to look at. The rest stays in the README.
- **The image** for `linux/amd64` and `linux/arm64`, for a Raspberry Pi or a NAS. Without cgo that is
  cross-compiling and needs no emulation. The `HEALTHCHECK` works in both.
- **Backup and restore** for Docker: `deploy/scrinium-backup` works with both, and so does `docs/backup.md`.
- **Updating,** and moving from Podman to Docker and back with the same volumes.
- `make` uses Podman, or Docker if there is only that. The test servers in `dev/` too.

## The README

"Running it" shows both, Docker and Podman, next to each other and equally complete: the key, the first user, updates,
backup. What is the same is there only once. `docs/calendar.md` and `docs/backup.md` get the commands for both.

## CI

- Builds the image for both platforms on every pull request, without publishing it. Problems are seen before the merge.
- Starts `deploy/compose.yaml` with that image, waits until it is healthy, creates a user and logs in.
- Publishes it as `edge` from `main` and as `latest` from releases, as today. The label `org.opencontainers.image.source` connects the
  package with this repository.

## Out of scope

Kubernetes, Swarm, Helm, an all-in-one image, templates for the app stores of NAS systems, images on Docker Hub.

## New dependencies allowed

None in the program. Caddy only as an image in the example.

## Tests

- Docker as root, rootless Docker, `podman compose`: from nothing to the first mail, only with what the README says.
- Restart, update to a newer image, backup, restore into empty volumes, moving between Podman and Docker.
- Without the key, with a key that cannot be read, and with the port in use: a message that says what to do.
- Live updates, uploads and logging in behind Caddy.
- `arm64` at least with emulation. A real Raspberry Pi goes under "Not verified".
