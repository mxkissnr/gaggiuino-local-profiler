> **Sprache:** **Deutsch** | [English](Troubleshooting)

# Fehlersuche

## GLP erreicht die Maschine nicht

Öffne **Einstellungen → Maschinen** und teste dort die Verbindung. Der Test nennt den Grund.

1. Ist die Maschine an und im selben Netzwerk?
2. Trag ihre IP-Adresse statt eines Namens ein. Namen mit der Endung `.local` funktionieren in einem Container oft nicht.
3. Stimmt der Maschinentyp, Gaggiuino oder GaggiMate?

GLP verbindet sich von dem Server aus, auf dem es läuft. Deshalb kann sich die Seite der Maschine in deinem Browser öffnen, obwohl GLP sie nicht erreicht. Für Docker steht hier, [wie du aus dem Container heraus testest](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#die-maschine-ist-nicht-erreichbar).

## Neue Shots erscheinen nicht

- **Warte einen Moment.** Bei anderen Maschinen als der Standardmaschine kommen Shots mit dem nächsten regelmäßigen Sync, siehe `sync_interval` in den [Optionen](Configuration-de#optionen).
- **Steht unter Einstellungen → Maschinen "Sync angehalten"?** Das passiert, wenn die SD-Karte der Maschine getauscht oder ihr Shot-Zähler zurückgesetzt wurde. **Neue Shots importieren** setzt den Sync fort. Deine vorhandenen Shots bleiben, wie sie sind. Rückgängig machen lässt sich das nicht.
- **Hast du den Shot in GLP gelöscht?** Gelöschte Shots kommen nicht zurück. Sieh im Papierkorb nach.

## Ein Shot zeigt "Datum unbekannt"

Die Uhr der Maschine war nicht gestellt. Stell sie, dann bekommen neue Shots das richtige Datum. Shots ohne Datum zählen nicht in den Statistiken.

## Ein Shot hat keinen Score

Er war kürzer als 8 Sekunden, oder es floss kein Wasser. Siehe [Shot-Score](Shot-Score-de#wann-es-keinen-score-gibt).

## Der Live-Tab fehlt

Ist für die Maschine ein Schalter eingetragen, erscheint der Tab nur, solange dieser an ist. Prüfe den Schalter unter **Einstellungen → Maschinen**.

## Die Kamera öffnet sich nicht

Browser erlauben die Kamera nur über HTTPS. Öffne Home Assistant über seine HTTPS-Adresse oder nimm stattdessen ein Foto.

## Die Seite auf Port 8099 funktioniert nicht

| Meldung | Was hilft |
|---|---|
| Der Hostname wird abgelehnt | Trag deine Domain bei `allowed_hosts` in den [Optionen](Configuration-de#optionen) ein |
| Direkter Zugriff ist aus, oder Fehler 401 oder 403 | `expose_api_port` ist aus. Nutze GLP über Home Assistant oder [schalte es wieder ein](Data-and-Security-de#den-port-schließen) |

## Nichts hilft?

Such in den [GitHub-Issues](https://github.com/mxkissnr/gaggiuino-local-profiler/issues) oder frag im [Discord](https://discord.gg/CbPtWXKRev). Nenne bei einem Fehlerbericht bitte die GLP-Version und die Firmware der Maschine und häng ein Protokoll an:

- **Home Assistant:** Öffne die Seite der GLP-App und dort den Tab **Protokoll**.
- **Docker:** siehe [Logs](Configuration-de#logs).

Prüfe das Protokoll auf private Angaben wie Adressen, bevor du es teilst.
