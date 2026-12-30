# dinner-roulette

Middagsrouletten: vi bjuder hem folk varje lördag, ett helt år. Inspirerat av
[Our year of Saturday dinners](https://amandalitman.substack.com/p/our-year-of-saturday-dinners).

Sidan håller reda på

- **vilka vi äter med** — hushåll, vuxna och barn
- **vad de inte kan äta** — allergier och kost per person, samlat per middag
- **temat** — ett hjul som snurrar fram ett oanvänt tema, kul eller dumt
- **året** — varje lördag som en ruta, och vilka vi inte träffat på länge

En statisk Go-binär och en SQLite-fil, precis som husets andra tjänster.

---

## Prova på

```bash
make demo                                   # med Go
docker compose -f docker-compose.demo.yml up  # med Docker, från källkoden
docker run --rm -p 8080:8080 -e DEMO=true ghcr.io/o5ten/dinner-roulette:latest
```

<http://localhost:8080> — lösenord `demo`, redan ifyllt.

Demon fyller på sig själv med fyrtio veckor av middagar, sju hushåll och 32
teman. Allt ligger i en slängbar fil.

Att prova:

| | |
|---|---|
| Snurra ett tema | öppna en ledig lördag → **Snurra: dumt** |
| Se vad man inte får servera | öppna en middag och kryssa i gäster → **Att tänka på** |
| Lägga in en allergi | **Gäster** → ett hushåll → kryssa i kost |
| Planera en söndag | **Planera annan dag** överst på startsidan |
| Bläddra år | pilarna vid **Året** |

---

## På riktigt

```bash
cp .env.example .env     # sätt ROULETTE_PASSWORD och SESSION_SECRET
docker compose up -d     # → http://localhost:8083
```

Eller utan Docker:

```bash
ROULETTE_PASSWORD=hemligt go run ./cmd/server
```

En tom databas får startlistan av teman (`internal/themes`); sedan är det
sidan som äger dem.

### Inställningar

`config.yaml` — ligger i repot och följer med varje utrullning:

```yaml
site:
  title: Middagsrouletten
  timezone: Europe/Stockholm
dinner:
  weekday: saturday   # vilken dag middagen står på
  time: "17:00"
  weeks_ahead: 10     # hur många kommande som syns
```

Miljön — hemligheter, bara i `.env`:

| Variabel | |
|---|---|
| `ROULETTE_PASSWORD` | husets lösenord, krävs |
| `SESSION_SECRET` | `openssl rand -hex 32`; utan den loggas alla ut vid omstart |
| `SESSION_DAYS` | hur länge man är inloggad, 180 |
| `BASE_URL` | `https://…` slår på säkra cookies |
| `DB_PATH` | `data/roulette.db` |
| `DEMO` | `true` = demoläge. Aldrig skarpt |

---

## Utveckling

```bash
make check    # gofmt, vet, tester med -race, validera config.yaml
make          # alla kommandon
```

```
cmd/server         main, flaggor
internal/store     SQLite: hushåll, personer, teman, middagar
internal/web       handlers, templates/, static/
internal/demo      demodata och startteman
internal/themes    startlistan med teman
```

Utrullning: se [docs/deploy.md](docs/deploy.md).
