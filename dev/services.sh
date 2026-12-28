#!/bin/sh
# Throwaway test servers for development, with Podman, or Docker if there is only that. The tests in
# GitHub Actions use them, too.
#
#   dev/services.sh up       start them, and wait until they answer   (make services-up)
#   dev/services.sh down     stop them                                (make services-down)
#   dev/services.sh token    create the RustiCal user "dev", and print an app token for the tests
#   dev/services.sh app      run the image localhost/scrinium:dev next to them on :8080   (make app-up)
#   dev/services.sh app-down                                                              (make app-down)
#
# GreenMail (mail): any user name and password logs in, mailboxes are created on
# first use, everything is lost on restart.
#   IMAP     localhost:3143  (plain)    IMAPS localhost:3993
#   SMTP     localhost:3025  (plain)    SMTPS localhost:3465
#
# Dovecot (mail; has the IMAP extensions that GreenMail lacks, such as
# CONDSTORE and SPECIAL-USE): any user name with the password "pass",
# everything is lost when the container is removed.
#   IMAP         localhost:31143 (plain)
#   ManageSieve  localhost:34190 (plain), for rules and holiday replies
#   LMTP         localhost:31024 (TLS), for mail that they sort. Replies go to GreenMail.
#
# Radicale (calendars, contacts; the default server): users "alice", "bob", "carol",
# "dave", "erin" and "frank" with the password "pass", data is kept in the named volume
# scrinium-dev-radicale.
#   CalDAV/CardDAV  http://localhost:5232/
#
# RustiCal (calendars, contacts; second server so the DAV client is tested
# against two implementations): data in the volume scrinium-dev-rustical.
#   Web UI and CalDAV/CardDAV  http://localhost:4000/
#
# Never use these settings outside development.
#
# Where containers cannot publish ports, such as inside another container, SCRINIUM_DEV_NETWORK=host
# runs them all in the network of the computer.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
engine=${ENGINE:-$(command -v podman >/dev/null && echo podman || echo docker)}
net=${SCRINIUM_DEV_NETWORK:-scrinium-services}

# run <name> <ports> <options, image and arguments...>
run() {
  name=$1 ports=$2
  shift 2
  if [ "$net" != host ]; then
    for port in $ports; do set -- -p "$port:$port" "$@"; done
    set -- --network-alias "$name" "$@"
  else
    set -- --add-host greenmail:127.0.0.1 "$@" # for Dovecot, see dovecot.conf
  fi
  $engine rm -f "scrinium-services-$name" >/dev/null 2>&1 || true
  $engine run -d --name "scrinium-services-$name" --network "$net" "$@" >/dev/null
}

# at <name>: how the containers reach each other
at() { if [ "$net" = host ]; then echo localhost; else echo "$1"; fi; }

# answers <address>: an open port is not enough, because Docker and Podman open it before the server does.
# NOOP is a command of IMAP that needs no login.
answers() { case $1 in imap*) curl -s -o /dev/null -m 2 -X NOOP "$1" ;; *) curl -s -o /dev/null -m 2 "$1" ;; esac; }

case ${1:-} in
up)
  # Earlier versions ran them in a pod of this name, which would still have the ports.
  if [ "$engine" = podman ] && podman pod exists scrinium-services; then podman pod rm -f scrinium-services >/dev/null; fi
  if [ "$net" != host ]; then $engine network inspect "$net" >/dev/null 2>&1 || $engine network create "$net" >/dev/null; fi

  # GreenMail's own API is on 8080 by default, which is Scrinium's port.
  run greenmail "3025 3143 3465 3993" \
    -e "GREENMAIL_OPTS=-Dgreenmail.setup.test.all -Dgreenmail.hostname=0.0.0.0 -Dgreenmail.auth.disabled -Dgreenmail.verbose -Dgreenmail.api.port=8081" \
    docker.io/greenmail/standalone:2.1.18
  # SYS_CHROOT: its login processes lock themselves in.
  run dovecot "31143 34190 31024" --cap-add SYS_CHROOT -e "USER_PASSWORD={PLAIN}pass" \
    -v "$here/dovecot.conf:/etc/scrinium/dovecot.conf:ro,z" \
    docker.io/dovecot/dovecot:2.4.5 /dovecot/sbin/dovecot -F -c /etc/scrinium/dovecot.conf
  run radicale "5232" -v "$here/radicale-users:/etc/radicale-users:ro,z" -v scrinium-dev-radicale:/var/lib/radicale \
    ghcr.io/kozea/radicale:3.9.4 --hosts=0.0.0.0:5232 --auth-type=htpasswd --auth-htpasswd-filename=/etc/radicale-users \
    --auth-htpasswd-encryption=plain --storage-filesystem-folder=/var/lib/radicale/collections
  run rustical "4000" -v scrinium-dev-rustical:/var/lib/rustical ghcr.io/lennart-k/rustical:0.20.3

  i=0
  until answers imap://localhost:3143 && answers imap://localhost:31143 && answers http://localhost:5232/.web/ && answers http://localhost:4000; do
    i=$((i + 1))
    if [ $i -gt 30 ]; then
      echo "error: the test servers do not answer. Look at: $engine logs scrinium-services-greenmail (or -dovecot, -radicale, -rustical)" >&2
      exit 1
    fi
    sleep 1
  done
  ;;
down)
  $engine rm -f scrinium-services-greenmail scrinium-services-dovecot scrinium-services-radicale scrinium-services-rustical >/dev/null
  if [ "$net" != host ]; then $engine network rm "$net" >/dev/null 2>&1 || true; fi
  ;;
token)
  $engine exec scrinium-services-rustical rustical principals create dev --name Dev >/dev/null 2>&1 || true # there already
  token=$($engine exec scrinium-services-rustical rustical principals app-token create dev --name tests | tail -n 1)
  test -n "$token" && echo "$token"
  ;;
app)
  $engine rm -f scrinium-dev-app >/dev/null 2>&1 || true
  if [ "$net" != host ]; then set -- -p 127.0.0.1:8080:8080; else set --; fi
  # The key is public, so it must never be used anywhere else. Cookies over plain HTTP are for development only.
  $engine run -d --name scrinium-dev-app --network "$net" "$@" -v scrinium-dev-data:/data -v "$here/public.key:/run/secrets/key:ro,z" \
    -e SCRINIUM_LOG_LEVEL=debug -e SCRINIUM_INSECURE_COOKIES=1 -e SCRINIUM_SECRET_KEY_FILE=/run/secrets/key \
    -e "SCRINIUM_DAV_URL=http://$(at radicale):5232" localhost/scrinium:dev >/dev/null
  echo "Scrinium is at http://localhost:8080. The code for the first user: $engine logs scrinium-dev-app"
  echo "Its test servers: mail at $(at greenmail), IMAP port 3143 and SMTP port 3025, and the built-in calendar server."
  ;;
app-down)
  $engine rm -f scrinium-dev-app >/dev/null
  ;;
*)
  echo "usage: dev/services.sh up | down | token | app | app-down" >&2
  exit 2
  ;;
esac
