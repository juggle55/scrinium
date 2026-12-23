#!/bin/sh
# Sends a few test messages to the GreenMail dev server (make services-up first).
# Uses only curl, which speaks SMTP.
set -eu

SMTP_URL="${SMTP_URL:-smtp://localhost:3025}"
TO="${TO:-alice@example.test}"

send() {
  from="$1"; subject="$2"; body="$3"
  printf 'From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s.%s@scrinium.test>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n' \
    "$from" "$TO" "$subject" "$(LC_ALL=C date '+%a, %d %b %Y %H:%M:%S %z')" "$(date +%s)" "$$-$(od -An -N4 -tu4 /dev/urandom | tr -d ' ')" "$body" |
    curl --silent --show-error --url "$SMTP_URL" \
      --mail-from "$(printf '%s' "$from" | sed 's/.*<\(.*\)>.*/\1/')" \
      --mail-rcpt "$TO" --upload-file -
  echo "sent: $subject"
}

send "Bob Example <bob@example.test>"     "Welcome to Scrinium"   "If you can read this in the unified inbox, IMAP sync works."
send "Carol Example <carol@example.test>" "Lunch on Friday?"        "Kantine um 12? Oder lieber Döner am Kotti?"
send "Newsletter <news@example.test>"     "Your weekly digest"      "Nothing important. Good for testing the list view."
