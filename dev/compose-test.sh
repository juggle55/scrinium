#!/bin/sh
# Tries deploy/compose.yaml from nothing to the first mail, the way the README says, with a backup, a
# restore, an update and Caddy in between. GitHub Actions runs it with Docker, rootless Docker and Podman.
#
#   dev/compose-test.sh localhost/scrinium:dev
#
# It uses the real names of containers and volumes, so it refuses to run where one of them exists.
#
#   ENGINE=podman   podman-compose in place of docker compose
#   FROM=<dir>      first restore the backup that another run left there with TO=<dir>, for moving between the two
#   INSIDE=1        do not publish ports, and ask from a container, where publishing does not work
set -eu
image=${1:?usage: dev/compose-test.sh <image>}
engine=${ENGINE:-docker}
deploy=$(cd "$(dirname "$0")/../deploy" && pwd)
case $engine in podman) compose=podman-compose ;; *) compose="$engine compose" ;; esac

volumes="scrinium-data scrinium-backups radicale-data scrinium-caddy-data scrinium-caddy-config"
containers="scrinium radicale scrinium-caddy scrinium-test-greenmail"
for name in $volumes; do
  if $engine volume inspect "$name" >/dev/null 2>&1; then echo "error: the volume $name exists, and this test would use and delete it" >&2; exit 1; fi
done
for name in $containers; do
  if $engine container inspect "$name" >/dev/null 2>&1; then echo "error: the container $name exists, and this test would replace it" >&2; exit 1; fi
done

dir=$(mktemp -d)
finish() {
  status=$?
  trap - EXIT
  if [ $status != 0 ]; then
    echo "FAILED at: $current. The logs, without setup codes:"
    # GitHub shows this at the run, also without a login.
    if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::error title=compose-test.sh::$engine failed at: $current"; fi
    for name in $containers; do echo "--- $name"; $engine logs "$name" 2>&1 | grep -v setup_code | tail -n 8 | cut -c1-300 || true; done
  fi
  cd "$dir" && { $compose down >/dev/null 2>&1 || true; }
  for name in $containers; do $engine rm -f "$name" >/dev/null 2>&1 || true; done
  for name in $volumes; do $engine volume rm "$name" >/dev/null 2>&1 || true; done
  rm -rf "$dir"
  exit $status
}
trap finish EXIT
trap 'exit 1' INT TERM

current=""
step() { current=$*; echo "== $*"; }
fail() {
  echo "error: $*" >&2
  if [ -n "${GITHUB_ACTIONS:-}" ]; then echo "::error title=$engine, $current::$*"; fi
  exit 1
}

cp "$deploy"/compose*.yaml "$deploy/Caddyfile" "$dir"
cd "$dir"
# A mail server next to them.
cat > test.yaml <<'EOF'
services:
  greenmail:
    container_name: scrinium-test-greenmail
    image: docker.io/greenmail/standalone:2.1.18
    environment:
      GREENMAIL_OPTS: -Dgreenmail.setup.test.all -Dgreenmail.hostname=0.0.0.0 -Dgreenmail.auth.disabled
EOF
export COMPOSE_FILE=compose.yaml:test.yaml SCRINIUM_IMAGE="$image" SCRINIUM_PORT=18080 RADICALE_PORT=15232
export SCRINIUM_DOMAIN=localhost CADDY_HTTP_PORT=18081 CADDY_HTTPS_PORT=18443
if [ -n "${INSIDE:-}" ]; then
  sed -i '/ports:/d;/_PORT/d' compose*.yaml
  curl() { $engine exec -i radicale curl "$@"; }
  plain=http://scrinium:8080
else
  plain=http://localhost:18080
fi
base=$plain caddy=""

# call <method> <path> [body]: as the user, if there is a cookie
call() {
  curl -sS --fail-with-body -k -m 30 $caddy -X "$1" -H "Origin: $base" -H "Cookie: ${cookie:-}" ${3:+-H "Content-Type: application/json"} ${3:+--data-binary "$3"} "$base$2"
}
# enter <path> <body>: logs in, and keeps the cookie. __Host- in front of its name asks browsers for HTTPS, not curl.
enter() {
  cookie=$(curl -sS --fail-with-body -k -m 30 $caddy -D - -o /dev/null -H "Origin: $base" -H "Content-Type: application/json" --data-binary "$2" "$base$1" |
    tr -d '\r' | sed -n 's/^[Ss]et-[Cc]ookie: \([^;]*\).*/\1/p' | head -n 1)
  [ -n "$cookie" ] || fail "no session after $1"
}
login() { enter /api/v1/auth/login "{\"name\":\"me\",\"password\":\"$password\"}"; }
# until <seconds> <what> <command...>
until_ok() {
  left=$1 what=$2
  shift 2
  until "$@" >/dev/null 2>&1; do
    left=$((left - 1))
    [ $left -gt 0 ] || fail "$what"
    sleep 1
  done
}
healthy() { $engine exec scrinium /scrinium healthcheck; }
# health: what the engine says about Scrinium. Podman may know no check, see compose.yaml, and
# needs systemd to run it by itself, which not every computer has.
health() {
  if [ "$engine" = podman ]; then podman healthcheck run scrinium >/dev/null 2>&1 || true; fi
  $engine container inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{end}}' scrinium
}
reported() {
  case $(health) in healthy) true ;; '') [ "$engine" = podman ] ;; *) false ;; esac
}
has() { call GET "$1" | grep -q "$2"; }
up() { $compose up -d >up.log 2>&1 || { cat up.log; fail "compose up"; }; until_ok 25 "Scrinium does not start" healthy; }
down() { $compose down >/dev/null 2>&1; }
empty() { down; for name in scrinium-data scrinium-backups radicale-data; do $engine volume rm "$name" >/dev/null 2>&1 || true; done; }
# restore <dir>: into empty volumes, with the commands of docs/backup.md
restore() {
  $compose run --rm -T scrinium restore --yes - < "$(ls "$1"/scrinium-*.db)" 2>&1 | tail -n 3
  $engine run --rm -i -v radicale-data:/var/lib/radicale --entrypoint tar ghcr.io/kozea/radicale:3.9.4 -x -C /var/lib/radicale < "$(ls "$1"/radicale-*.tar)"
}
subject=""
arrived() {
  inbox=$(call GET /api/v1/mailboxes | grep -o '{[^{}]*"role":"inbox"[^{}]*' | sed -n 's/.*"id":\([0-9]*\).*/\1/p' | head -n 1)
  has "/api/v1/messages?mailbox=$inbox" "$subject"
}
# mail: sends one, and waits until Scrinium shows it. GreenMail forgets those from before a restart.
number=0
mail() {
  number=$((number + 1))
  subject="Mail number $number"
  until_ok 30 "GreenMail does not answer" $engine exec radicale curl -sf -m 2 -X NOOP imap://greenmail:3143
  printf 'From: bob@example.test\r\nTo: me@example.test\r\nSubject: %s\r\n\r\nHello\r\n' "$subject" |
    $engine exec -i radicale curl -sS smtp://greenmail:3025 --mail-from bob@example.test --mail-rcpt me@example.test --upload-file -
  until_ok 60 "$subject does not arrive" arrived
}
password=a-long-password-for-the-test dav=another-long-password

if [ -n "${FROM:-}" ]; then
  step "Move here from the other one, with its backup and its key"
  mkdir -m 700 secrets
  cp "$FROM/scrinium.key" secrets/ && chmod 644 secrets/scrinium.key
  restore "$FROM"
  up
  login
  until_ok 60 "the account is not there after moving" has "/api/v1/accounts" '"builtin":true'
  until_ok 30 "Radicale does not know the user after moving" $engine exec radicale curl -sf -u "me:$dav" -X PROPFIND http://localhost:5232/me/
  empty
  rm -r secrets
fi

step "Without the key"
$compose up -d >up.log 2>&1 || true
sleep 3
if healthy >/dev/null 2>&1; then fail "it started without a key"; fi
if [ -d secrets ]; then # Docker makes a directory of what is not there, so Scrinium has to say what to do
  $engine logs scrinium 2>&1 | grep 'delete the directory' | tail -n 1 | grep . || fail "no message that says what to do"
  empty
  $engine run --rm -u 0 -v "$dir:/here" --entrypoint rmdir ghcr.io/kozea/radicale:3.9.4 /here/secrets/scrinium.key /here/secrets
else
  grep 'scrinium.key.*\(no such file\|does not exist\)' up.log | head -n 1 | grep . || fail "no message that names the key"
  empty
fi

step "The key"
mkdir -m 700 secrets && $engine run --rm "$image" keygen > secrets/scrinium.key && chmod 644 secrets/scrinium.key
[ "$(stat -c %a secrets)" = 700 ] || fail "others can open the folder with the key"

step "A key that Scrinium may not read"
chmod 600 secrets/scrinium.key
if [ "$(id -u)" != 65532 ]; then
  $engine run --rm -v "$dir/secrets/scrinium.key:/run/secrets/scrinium-key:ro" -e SCRINIUM_SECRET_KEY_FILE=/run/secrets/scrinium-key "$image" 2>&1 |
    grep 'chmod 644' || fail "no message that says what to do"
fi
chmod 644 secrets/scrinium.key

step "Radicale's first user"
printf '%s\n' "$dav" | $compose run --rm -T --entrypoint htpasswd radicale -i -B -c /var/lib/radicale/users me

step "Start, and create the first user with the code in the log"
up
if [ "$engine" = podman ] || [ -z "${INSIDE:-}" ]; then # inside, the engine of Docker may be another one
  until_ok 60 "$engine does not report it as healthy" reported
fi
code=$($engine logs scrinium 2>&1 | grep setup_code | tail -1 | sed 's/.*setup_code=\([^ ]*\).*/\1/')
enter /api/v1/setup "{\"code\":\"$code\",\"name\":\"me\",\"password\":\"$password\"}"
if $engine logs scrinium 2>&1 | grep 'level=WARN' | grep -v setup_code; then fail "a warning in a new installation"; fi

step "Nobody can write into the containers or gain rights"
for name in scrinium radicale; do
  $engine container inspect -f '{{.HostConfig.ReadonlyRootfs}} {{.HostConfig.SecurityOpt}}' "$name" | grep '^true .*no-new-privileges' >/dev/null || fail "$name is not locked down"
done
if $engine exec radicale touch /app/x 2>/dev/null; then fail "Radicale can write into its image"; fi

step "Mail and calendar"
account='{"color":"#AA3300","password":"any","mail":{"email":"me@example.test","username":"me@example.test","imapHost":"greenmail","imapPort":3143,"imapSecurity":"none","smtpHost":"greenmail","smtpPort":3025,"smtpSecurity":"none"}}'
until_ok 30 "Radicale does not answer" $engine exec radicale curl -sf -m 2 -u "me:$dav" -X PROPFIND http://radicale:5232/me/
call POST /api/v1/accounts "$account" >answer || fail "$(cat answer)"
call POST /api/v1/accounts "{\"dav\":{\"builtin\":true,\"username\":\"me\"},\"davPassword\":\"$dav\"}" >answer || fail "$(cat answer)"
mail

step "A setting in .env"
echo SCRINIUM_LOG_LEVEL=debug > .env
if [ "$engine" = podman ]; then down; fi # it does not notice a change of this file by itself
up
call GET /api/v1/auth/me >/dev/null
$engine logs scrinium 2>&1 | grep -q level=DEBUG || fail "the setting does not arrive"

step "Restart"
$compose restart >/dev/null 2>&1
until_ok 60 "it does not come back" healthy
mail # with the session from before

step "Backup, and restore into empty volumes"
mkdir backups
SCRINIUM_ENGINE=$engine SCRINIUM_BACKUPS=$dir/backups sh "$deploy/scrinium-backup"
ls backups
empty
restore backups
up
if (call GET /api/v1/auth/me) >/dev/null 2>&1; then fail "the old session still works"; fi
login
mail
until_ok 30 "Radicale has lost its user" $engine exec radicale curl -sf -u "me:$dav" -X PROPFIND http://localhost:5232/me/
if [ -n "${TO:-}" ]; then mkdir -p "$TO" && cp backups/* secrets/scrinium.key "$TO"; fi

step "Behind Caddy"
down
export COMPOSE_FILE=compose.yaml:test.yaml:compose.caddy.yaml
up
base=https://localhost
if [ -n "${INSIDE:-}" ]; then
  caddy="--connect-to ::scrinium-caddy:443"
else
  base=https://localhost:18443 caddy=""
fi
until_ok 60 "Caddy does not answer" call GET /healthz
login
mail
[ "$(curl -sk $caddy -o /dev/null -w '%{http_version}' "$base/healthz")" = 2 ] || fail "no HTTP/2"
{ curl -skN -m 4 $caddy -H "Cookie: $cookie" "$base/api/v1/events" || true; } | grep -q . || fail "no live updates"
head -c 5000000 /dev/urandom | base64 | head -c 5000000 > big.txt
draft=$(call POST /api/v1/drafts '{}' | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
[ -n "$draft" ] || fail "no draft"
curl -sSk --fail-with-body $caddy -H "Origin: $base" -H "Cookie: $cookie" -F "draftId=$draft" -F "file=@-;filename=big.txt" "$base/api/v1/uploads" < big.txt | grep -q big.txt || fail "no upload"
if curl -sk -o /dev/null --fail $caddy -H "Origin: https://other.example" -H "Content-Type: application/json" --data-binary '{}' "$base/api/v1/auth/login"; then fail "another site can log in"; fi
curl -sk -o /dev/null $caddy -H "Origin: $base" -H "X-Forwarded-For: 6.6.6.6" -H "Content-Type: application/json" --data-binary '{"name":"me","password":"wrong"}' "$base/api/v1/auth/login"
who=$($engine logs scrinium 2>&1 | grep 'failed login' | tail -n 1 | sed -n 's/.* ip=\([0-9a-f.:]*\).*/\1/p')
echo "Scrinium sees $who"
case $who in
'') fail "Scrinium does not know who asks" ;;
6.6.6.6) fail "Scrinium believes an address that the client has made up" ;;
10.231.64.200)
  # Podman without root passes on what arrives at a port from within the network of the container,
  # so everyone has Caddy's own address. compose.caddy.yaml says what that means.
  [ "$engine" = podman ] || fail "Scrinium takes everyone for Caddy ($who)"
  ;;
esac

step "Without the calendar"
down
export COMPOSE_FILE=compose.yaml:compose.mail.yaml
up
if $engine container inspect radicale >/dev/null 2>&1; then fail "Radicale runs"; fi

step "Update from the last release"
empty
export COMPOSE_FILE=compose.yaml:test.yaml
base=$plain caddy=""
printf '%s\n' "$dav" | $compose run --rm -T --entrypoint htpasswd radicale -i -B -c /var/lib/radicale/users me
SCRINIUM_IMAGE=ghcr.io/juggle55/scrinium:latest
$engine pull "$SCRINIUM_IMAGE" >/dev/null 2>&1
up
printf '%s\n' "$password" | $engine exec -i scrinium /scrinium user add me
SCRINIUM_IMAGE=$image
up
$engine container inspect -f '{{.Config.Image}}' scrinium
login

echo "All of it works with $($engine --version)."
