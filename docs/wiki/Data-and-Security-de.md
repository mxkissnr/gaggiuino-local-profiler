> **Sprache:** **Deutsch** | [English](Data-and-Security)

# Daten & Sicherheit

## Kurz gesagt

- Deine Daten bleiben auf deinem eigenen Server. Es gibt kein Konto und keine Telemetrie.
- **Wer Port 8099 erreicht, kann standardmäßig alles in GLP lesen, ändern und löschen.** Lass den Port im Heimnetz und leite ihn nie ins Internet weiter.
- Du nutzt GLP nur über die Seitenleiste von Home Assistant? Dann schließ den Port, siehe unten.

## Wo deine Daten liegen

Alles liegt im Ordner `/data` der App und übersteht Updates und Neustarts.

| Datei | Inhalt |
|---|---|
| `glp.db` | Shots, Notizen, Bibliothek, Wartung, Bestellungen und Einstellungen (SQLite-Datenbank) |
| `bean-images/` | Fotos |
| `api_token.txt` | API-Token |
| `kiosk_key` | Schlüssel für das Bestell-Tablet |

Eine Kopie bekommst du unter **Einstellungen → Daten → Backup und Wiederherstellung**. Auch ein Home-Assistant-Backup enthält GLP.

## Wer GLP erreicht

- **Über Home Assistant:** Home Assistant hat bereits geprüft, wer du bist.
- **Direkt über Port 8099:** Jede Datenanfrage braucht den API-Token. GLP gibt ihn jedem, der den Port öffnen kann, weil die installierte App und die Order Card mit direkter Adresse ihn brauchen. Die eigentliche Grenze ist also der Port, nicht der Token. Unter **Einstellungen → Entwickler** bleibt der Token verdeckt, bis du auf das Auge tippst.
- **Kiosk:** Der Link fürs Tablet hat einen eigenen Schlüssel. Damit lassen sich nur Menü und Warteschlange lesen und Bestellungen aufgeben.

### Den Port schließen

| Du möchtest | So geht es |
|---|---|
| GLP nur über Home Assistant nutzen | Leere in den Netzwerk-Einstellungen der App den Host-Port für `8099/tcp` und starte die App neu |
| einen Kiosk oder eine schon eingerichtete Order Card behalten | Setze `expose_api_port` auf `false`. GLP gibt den Token dann niemandem außerhalb von Home Assistant. Die Seite auf Port 8099 funktioniert im Browser dann nicht mehr |

Einen neuen Token bekommst du, wenn du `/data/api_token.txt` löschst und die App neu startest. Eine Order Card mit direkter Adresse braucht danach den neuen Token.

Die Einzelheiten stehen im [Vertrauensmodell](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#vertrauensmodell).

### Weiterer Schutz

- GLP lehnt Anfragen für unbekannte Hostnamen ab. Eine eigene Domain trägst du unter `allowed_hosts` ein, siehe [Konfiguration](Configuration-de#optionen).
- Backups enthalten den API-Token und den MQTT-Login nur, wenn du sie mit einer Passphrase einschließt.
- WLAN- oder MQTT-Passwörter herunterladen und den Schalter einer Maschine ändern geht nur, wenn du GLP über Home Assistant öffnest. In reinem Docker enthalten solche Downloads keine Maschinen-Passwörter.
- Maschinen-Backups enthalten nie WLAN- oder MQTT-Passwörter, außer du lädst eines von einer Gaggiuino als Datei herunter; GLP fragt vorher nach.

## Womit GLP spricht

| Ziel | Wofür |
|---|---|
| Deine Maschinen | Shots, Live-Daten, Profile |
| Home Assistant | Liest den Schalter der Maschine, schaltet ihn und verschickt Benachrichtigungen |
| GitHub | Sucht nach Updates; lädt einmalig die Modelle für Foto-Sticker |
| Webseiten von Röstereien | Nur, wenn du eine Bohne per Link importierst |
| Open Food Facts | Nur, wenn du einen Barcode nachschlägst |
| OpenStreetMap | Findet die Anbauregion einer Bohne auf der Karte |

## Sync

GLP kopiert Shots nur von der Maschine und löscht dort nie etwas. Es schaut im Abstand von `sync_interval` nach, bei der Standardmaschine auch direkt nach jedem Bezug. Shots, die du in GLP gelöscht hast, bleiben gelöscht.

## API

Alle Endpunkte stehen in der [OpenAPI-Datei](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/go/internal/system/openapi.yaml). Sicherheitsprobleme melde bitte als [private Meldung](https://github.com/mxkissnr/gaggiuino-local-profiler/security/advisories/new) statt als öffentliches Issue.
