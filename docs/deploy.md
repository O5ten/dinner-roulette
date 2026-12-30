# Utrullning till quebec

Samma kedja som husets tjänster (`booking`, `dinner`, `members`):

```
push till main ─▶ CI ─▶ Build and publish image ─▶ Deploy to quebec
                        ghcr.io/o5ten/dinner-roulette     ssh deploy@ssh.rudbeckia.nu dinner-roulette
```

Repot ligger under **O5ten**, inte i organisationen `kollektivhuset-rudbeckia`,
så organisationens `QUEBEC_*` når inte hit. Det är bra: den gemensamma nyckeln
kan starta om alla husets tjänster. Den här tjänsten har en **egen nyckel** vars
forced command bara kan rulla ut `dinner-roulette`.

```
GitHub Actions ──ssh (egen nyckel)──▶ deploy@quebec
                                       └ command="/usr/local/bin/deploy-roulette"
                                           └ SSH_ORIGINAL_COMMAND=dinner-roulette /usr/local/bin/deploy
                                               └ /srv/dinner-roulette: docker compose pull && up -d  (:8083)

https://dinners.05ten.se ─▶ gateway (nginx-container, --network=host)
                             conf: ~kitain/git/nginx-lima/conf.d/dinners.05ten.se.conf
                             cert: /etc/letsencrypt/live/dinners.05ten.se  (certbot standalone :8888)
```

## Engångsjobb

### 1. DNS

`dinners.05ten.se` → `46.59.68.129` (samma som `lunch.05ten.se`).

### 2. Root på quebec

[`deploy/quebec-setup.sh`](../deploy/quebec-setup.sh) gör allt som kräver root, och
går att köra igen:

| Steg | |
|---|---|
| certifikat | `certbot certonly --standalone --http-01-port 8888 -d dinners.05ten.se` — gatewayens `acme.inc` proxar dit, ingen omstart |
| `/srv/dinner-roulette/.env` | frågar efter lösenordet, slumpar `SESSION_SECRET` |
| `/usr/local/bin/deploy` | en gren `dinner-roulette)`, med säkerhetskopia och `sh -n` före |
| `/usr/local/bin/deploy-roulette` | låser nyckeln till den grenen |
| `~deploy/.ssh/authorized_keys` | nyckeln, med forced command |

```bash
scp deploy/quebec-setup.sh ssh.rudbeckia.nu:
ssh -t ssh.rudbeckia.nu sudo sh quebec-setup.sh
```

### 3. Gatewayen (som kitain)

Först när certifikatet finns — en `.conf` som pekar på ett saknat certifikat
fäller gatewayen för *alla* sajter vid nästa omladdning.

```bash
cd ~/git/nginx-lima/conf.d
mv dinners.05ten.se.conf.pending dinners.05ten.se.conf
docker exec gateway nginx -t && docker exec gateway nginx -s reload
```

### 4. Hemligheter i repot

```bash
R=O5ten/dinner-roulette
gh secret set QUEBEC_SSH_KEY  -R $R < ~/.ssh/id_ecdsa_dinners
gh secret set QUEBEC_HOST     -R $R -b ssh.rudbeckia.nu
gh secret set QUEBEC_USER     -R $R -b deploy
ssh-keyscan ssh.rudbeckia.nu | gh secret set QUEBEC_KNOWN_HOSTS -R $R
```

Jämför fingeravtrycken från `ssh-keyscan` med `~/.ssh/known_hosts` först.

### 5. Imagen måste vara publik

quebec har ingen GitHub-inloggning. Efter första bygget:
**github.com/O5ten?tab=packages → dinner-roulette → Package settings → Change
visibility → Public**. Kör sedan **Actions → Deploy to quebec → Run workflow**.

## Vad som skickas

`config.yaml`, `docker-compose.yml`, `DEPLOYED_SHA` — samma tre som de andra.
`.env` rörs aldrig.

## Tillstånd

| | Var | Går att göra om? |
|---|---|---|
| Middagar, gäster, kost, teman | volymen `dinner-roulette_roulette-data` | **Nej** |
| Hemligheter | `/srv/dinner-roulette/.env` | Nej, bara bytas |
| Allt annat | repot / ghcr | Ja |

## Säkerhetskopia

```bash
cd /srv/dinner-roulette
docker compose stop roulette
docker run --rm -v dinner-roulette_roulette-data:/d -v /backup:/b alpine \
    tar czf /b/roulette-$(date +%F).tgz -C /d .
docker compose start roulette
```

## När något går fel

```bash
cd /srv/dinner-roulette
docker compose logs --tail 50 roulette
sed -i 's/:latest/:sha-abc1234/' docker-compose.yml && docker compose up -d   # pinna en version
```

Rulla ut igen: **Actions → Deploy to quebec → Run workflow**.
