> **Sprache:** **Deutsch** | [English](Configuration)

# Installation & Konfiguration

> GLP in normalem Docker? Siehe [Docker standalone](#docker-standalone-ohne-home-assistant-supervisor).

## Bevor du anfängst

Du brauchst eine Maschine mit Gaggiuino- oder GaggiMate-Firmware, die Home Assistant über das Netzwerk erreicht. Bei einer Gaggiuino kannst du das im Terminal von Home Assistant testen:

```bash
curl http://<maschinen-ip>/api/system/status
```

## Installation

1. Öffne in Home Assistant **Einstellungen → Apps → App Store**.
2. Klicke auf **⋮ → Repositories** und füge `https://github.com/mxkissnr/gaggiuino-local-profiler` hinzu.
3. Installiere **Gaggiuino Local Profiler**, starte die App und klicke auf **Web-Oberfläche öffnen**.
4. Der Einrichtungsassistent fragt nach der Adresse deiner Maschine.

## Maschinen

Maschinen legst du in GLP unter **Einstellungen → Maschinen** an und änderst sie dort, nicht in den App-Optionen. Das gilt auch für die erste. **Verbindung testen** sagt dir, woran es liegt, wenn GLP eine Maschine nicht erreicht. Siehe [Kompatibilität](Compatibility-de).

## Optionen

Sie stehen in Home Assistant auf der Konfigurationsseite der App. Die Standardwerte passen für die meisten.

| Option | Beschreibung | Standard |
|---|---|---|
| `sync_interval` | Wie oft GLP nach neuen Shots schaut, in Minuten (1–60) | `5` |
| `preheat_time` | Aufheizzeit in Minuten (1–120). Eine Gaggiuino mit Firmware main-12fe499 oder neuer nutzt ihre eigene | `20` |
| `enable_orders` | Schaltet Bestellungen und Kiosk ein | `false` |
| `debug_logging` | Schreibt mehr Einzelheiten ins Log | `false` |
| `expose_api_port` | Bei `false` gibt GLP den API-Token nicht mehr außerhalb von Home Assistant heraus. Siehe [Daten & Sicherheit](Data-and-Security-de#den-port-schließen) | `true` |
| `allowed_hosts` | Eigene Domains für GLP, durch Kommas getrennt, zum Beispiel `glp.example.com`. Nur hinter einem Reverse Proxy nötig; IP-Adressen und lokale Namen funktionieren immer | leer |

## Steckdosen-Steuerung (optional)

Wähle unter **Einstellungen → Maschinen** den Schalter der Maschine aus Home Assistant. GLP zeigt dann oben einen Ein/Aus-Knopf, und der Tab **Live** erscheint nur, solange die Maschine an ist.

## Auto-Sync

Neue Shots kommen von selbst: bei der Standardmaschine wenige Sekunden nach dem Bezug, bei weiteren Maschinen spätestens im Abstand von `sync_interval`. Die GLP-Integration brauchst du dafür nicht. **↻ Sync** oben holt sie sofort.

Zeigt **Einstellungen → Maschinen** an, dass der Sync angehalten ist, kann GLP die Shot-Nummern der Maschine nicht mehr zuordnen, zum Beispiel nach einem Tausch der SD-Karte. [Was du tun kannst](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#sync-angehalten-neue-shots-kommen-nicht-an)

## Docker standalone (ohne Home Assistant Supervisor)

Für HA Container, HA Core, Unraid, TrueNAS SCALE, Synology und andere Docker-Hosts.

```bash
docker run -d --name glp --restart unless-stopped \
  -p 8099:8099 -v ./data:/data \
  -e TZ=Europe/Berlin \
  ghcr.io/mxkissnr/gaggiuino-local-profiler/amd64:latest
```

Auf ARM `amd64` durch `aarch64` oder `armv7` ersetzen. Im `/data`-Volume liegen Shots und Bibliothek, also behalten. Danach `http://<docker-host>:8099` öffnen und die Maschine unter **Einstellungen → Maschinen** anlegen.

Es gibt auch eine fertige [`docker-compose.standalone.yml`](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/docker-compose.standalone.yml). Die Optionen aus der Tabelle oben werden als Umgebungsvariablen gesetzt; siehe [alle Variablen und die Unterschiede zur HA-App](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md).

### Logs

Die Befehle gehen davon aus, dass der Container `glp` heißt (`docker ps` zeigt den Namen).

1. Problem nachstellen.
2. Log speichern: `docker logs glp > glp.log 2>&1`

### Debug-Logs

1. Debug-Logging einschalten:
   - **Docker Compose:** `GLP_DEBUG_LOGGING=true` in eine `.env`-Datei neben der Compose-Datei schreiben, dann `docker compose -f docker-compose.standalone.yml up -d`. Bei eigener Compose-Datei `- GLP_DEBUG_LOGGING=true` unter `environment:` eintragen.
   - **docker run:** `docker rm -f glp`, dann mit dem gewohnten Befehl plus `-e GLP_DEBUG_LOGGING=true` und demselben `/data`-Volume neu starten.
2. Problem nachstellen.
3. Log speichern: `docker logs glp > glp-debug.log 2>&1`. Die zusätzlichen Zeilen beginnen mit `[debug]`.
4. Debug-Logging wieder ausschalten.

Vor dem Weitergeben das Log auf private Angaben (Adressen, Hostnamen) prüfen.
