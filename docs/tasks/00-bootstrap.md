# 00 · Bootstrap: make the skeleton build and run

The M0 skeleton was written without network access and never fully built.
Make everything work **without adding features**.

## Steps

1. **Dependencies.** Run `go mod tidy` and `cd web && npm install`. Commit
   `go.sum` and `web/package-lock.json`. Then switch the `Containerfile` and
   `.github/workflows/ci.yml` from `npm install` to `npm ci`.
2. **Module path.** Read the GitHub owner from `git remote get-url origin` and
   change the Go module path from `scrinium` to `github.com/<owner>/scrinium`
   (all imports). Replace `OWNER` in `deploy/scrinium.container`.
3. **Tests.** `make test` must pass, including `internal/db/db_test.go` with
   the real `modernc.org/sqlite` driver. Check the DSN in
   `internal/db/driver.go` (`_pragma=...`, `_txlock=immediate`) against the
   driver's documentation and confirm with a test that WAL mode and foreign
   keys are actually on.
4. **Binary.** `make build`, run `./bin/scrinium`, and check `/healthz`,
   `/api/v1/status` and that the web UI is served, including a client route
   such as `/inbox/1` falling back to `index.html`.
5. **Image.** Build the container image (podman if available, otherwise
   docker), run it, and check that `/scrinium healthcheck` reports healthy and
   a named volume on `/data` is writable by the nonroot user.
6. **Test servers.** Start the containers from `dev/services.yaml`
   (`podman kube play`, or one `docker run` per container if podman is
   missing). Check:
   - GreenMail accepts IMAP on 3143 and SMTP on 3025; `make seed` delivers.
   - Radicale starts with the arguments in the YAML and answers on 5232.
   - RustiCal answers on 4000, and the container name used by
     `make rustical-user` is right.
   Fix the YAML files and the Makefile where needed, and pin every image to a
   concrete version instead of `latest`.
7. **CI.** Push the branch and make sure the workflow passes.

## Out of scope

New features, new dependencies other than `modernc.org/sqlite`, design
changes.

## Done when

- `make test`, `make build` and `make container` work on a fresh clone.
- The image runs and reports healthy.
- `make services-up` starts all three test servers.
- CI is green.
