#!/bin/sh
# One-time root setup on quebec for dinner-roulette. Safe to run again: every
# step checks whether it is already done.
#
#   scp deploy/quebec-setup.sh ssh.rudbeckia.nu:
#   ssh -t ssh.rudbeckia.nu sudo sh quebec-setup.sh
#
# It does, in order:
#   1. a certificate for dinners.05ten.se (certbot standalone on :8888, which
#      the gateway's acme.inc already proxies to — no gateway restart)
#   2. /srv/dinner-roulette with a .env (asks for the site password)
#   3. a dinner-roulette branch in /usr/local/bin/deploy
#   4. /usr/local/bin/deploy-roulette, the forced command for this repo's key
#   5. that key in ~deploy/.ssh/authorized_keys, able to run only (4)
#
# The gateway's vhost is not here: it lives in kitain's nginx-lima repo.
set -eu

DOMAIN=dinners.05ten.se
DIR=/srv/dinner-roulette
DEPLOY=/usr/local/bin/deploy
WRAPPER=/usr/local/bin/deploy-roulette
KEYS=~deploy/.ssh/authorized_keys
PUBKEY='ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQAAAAIbmlzdHAzODQAAABhBOgz/H14GJLNvihJoKXjBeVnfm0ECrPscLH2g8OzI1gShWbspaDYtP6hUeyxDd8exG8soaPRm2Hpfp9U8xDWCZApKkIrYSZTd7OiwLvqtWr+zxYOzFD/g/3h/iaPoVMX4w== deploy dinner-roulette'

[ "$(id -u)" = 0 ] || { echo "run with sudo" >&2; exit 1; }

echo "==> 1. certificate for $DOMAIN"
if [ -d "/etc/letsencrypt/live/$DOMAIN" ]; then
    echo "    already there"
else
    certbot certonly --standalone --http-01-port 8888 --non-interactive \
        --agree-tos --keep-until-expiring -d "$DOMAIN"
fi

echo "==> 2. $DIR"
install -d -o deploy -g deploy -m 755 "$DIR"
if [ -f "$DIR/.env" ]; then
    echo "    .env already there, left alone"
else
    printf '    password for the site (what you and your wife log in with): '
    stty -echo; read -r PW; stty echo; echo
    [ -n "$PW" ] || { echo "    empty password, stopping" >&2; exit 1; }
    umask 077
    cat > "$DIR/.env" <<ENV
ROULETTE_PASSWORD=$PW
SESSION_SECRET=$(openssl rand -hex 32)
BASE_URL=https://$DOMAIN
ENV
    chown deploy:deploy "$DIR/.env"
    chmod 600 "$DIR/.env"
    echo "    wrote .env"
fi

echo "==> 3. branch in $DEPLOY"
if grep -q '^    dinner-roulette)' "$DEPLOY"; then
    echo "    already there"
else
    cp -p "$DEPLOY" "$DEPLOY.bak-$(date +%F-%H%M%S)"
    tmp=$(mktemp)
    awk '
        /^    '"''"'\)$/ && !done {
            print "    dinner-roulette)"
            print "        # O5ten/dinner-roulette. Reached only through deploy-roulette,"
            print "        # with its own key: the shared house key is not in that repo."
            print "        NAME=dinner-roulette; SVC=roulette; CONTAINER=dinner-roulette; PORT=8083"
            print "        READY='"'"'listening'"'"'"
            print "        UNREADY='"'"'did not log that it is listening'"'"'"
            print "        ;;"
            done = 1
        }
        { print }
        END { if (!done) exit 1 }
    ' "$DEPLOY" > "$tmp" || { rm -f "$tmp"; echo "    could not find the '') branch to insert before" >&2; exit 1; }
    sh -n "$tmp" || { rm -f "$tmp"; echo "    the edited script does not parse; left as it was" >&2; exit 1; }
    install -o root -g root -m 755 "$tmp" "$DEPLOY"
    rm -f "$tmp"
    echo "    added"
fi

echo "==> 4. $WRAPPER"
cat > "$WRAPPER.tmp" <<'SH'
#!/bin/sh
# Forced command for O5ten/dinner-roulette's deploy key: whatever the other
# end asks for, it deploys dinner-roulette and nothing else.
SSH_ORIGINAL_COMMAND=dinner-roulette exec /usr/local/bin/deploy
SH
install -o root -g root -m 755 "$WRAPPER.tmp" "$WRAPPER"
rm -f "$WRAPPER.tmp"

echo "==> 5. key in $KEYS"
KEYBODY=$(echo "$PUBKEY" | awk '{print $2}')
if grep -qF "$KEYBODY" "$KEYS"; then
    echo "    already there"
else
    cp -p "$KEYS" "$KEYS.bak-$(date +%F-%H%M%S)"
    echo "command=\"$WRAPPER\",no-agent-forwarding,no-port-forwarding,no-pty,no-user-rc,no-X11-forwarding $PUBKEY" >> "$KEYS"
    echo "    added"
fi

echo "==> done. Next: the gateway vhost, then a deploy from GitHub Actions."
