> **Sprache:** **Deutsch** | [English](Features)

# Features

Eine kurze Übersicht. Die Einzelheiten stehen auf den verlinkten Seiten.

**Auf dieser Seite:** [Shots](#shots) · [Live](#live) · [Einwählen](#einwählen) · [Kaffee-Bibliothek](#kaffee-bibliothek) · [Profile](#profile) · [Statistiken](#statistiken) · [Wartung](#wartung) · [Bestellungen und Kiosk](#bestellungen-und-kiosk) · [Maschinen](#maschinen) · [Home Assistant und KI](#home-assistant-und-ki) · [App und Daten](#app-und-daten)

## Shots

- **Shot-Archiv:** jeder Shot mit Kurven für Druck, Fluss, Gewicht und Temperatur. Suche nach Profil, Bohne oder Mühle, sortiert nach Datum, Score, Bewertung oder Dauer.
- **Score und Empfehlung:** 0 bis 100 Punkte und ein klares Urteil, zum Beispiel feiner zu mahlen. Siehe [Shot-Score](Shot-Score-de).
- **Vergleich:** GLP legt den vorherigen Shot mit demselben Profil von selbst darüber. Du kannst auch zwei beliebige Shots nebeneinander vergleichen. Siehe [Verwendung](Usage-de#vergleichsmodus).
- **Notizen:** Bohne, Mühle, Mahlgrad, Dosis, TDS, Geschmack, Getränk, Sterne und ein Foto. Alles wird schon beim Tippen gespeichert.
- **Mehrere Bohnen in einem Shot:** bis zu vier, jede mit eigener Grammzahl.
- **Teilen und Export:** ein Bild des Shots zum Teilen, dazu `.shot`- und CSV-Dateien. Siehe [Downloads](Usage-de#downloads).

## Live

- **Live-Ansicht:** Druck, Fluss, Gewicht und Temperatur während des Bezugs, mit einem früheren Shot als Referenzkurve. Bei einer Gaggiuino ist das die Wassertemperatur; der Kessel selbst kann heißer sein.
- **Nächster Shot:** Bohne, Dosis, Mühle und Rezept vor dem Bezug wählen. GLP trägt sie am fertigen Shot ein.
- **Schnellbewertung:** Sterne und Geschmack direkt nach dem Shot, mit zwei Klicks.
- **Aufheizen:** ein Countdown, bis die Maschine bereit ist, auf Wunsch mit Benachrichtigung. Eine Gaggiuino mit Firmware main-12fe499 oder neuer liefert ihre eigene Aufheizzeit.
- **Ein/Aus-Knopf:** schaltet die Maschine über einen Schalter in Home Assistant. Siehe [Konfiguration](Configuration-de#steckdosen-steuerung-optional).

## Einwählen

- **Tab Dial-In:** die letzten Shots einer Bohne auf einen Blick, mit Mahlgrad, Verhältnis, Zeit und Score.
- **Geführtes Einwählen:** ⚠ experimentell. Schlägt einen Mahlgrad vor, wartet auf deinen Shot und schlägt den nächsten vor, bis es passt.
- **Profil-Dial-In:** ⚠ experimentell. Funktioniert genauso, ändert aber das Profil statt des Mahlgrads. Nur für Gaggiuino-Profile.

Nimm die Vorschläge als Startpunkt, nicht als Garantie. [So funktioniert beides](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#geführter-einwähl-assistent)

## Kaffee-Bibliothek

- **Bohnen:** ein Regal mit Fotos, Bestand, Tüten, eingefrorenen Portionen und Frische. Auf Wunsch meldet die App, wenn eine Bohne knapp wird.
- **Bohnen anlegen:** von der Webseite einer Rösterei, per Barcode oder QR-Code oder von Hand.
- **Aroma-Rad und Bohnenvergleich:** zeigt die Aromen einer Bohne und welche von zwei Bohnen bei dir besser läuft.
- **Mühlen:** mit eigener Mahlgrad-Skala, Nullpunkt und Verschleiß der Mahlscheiben.
- **Siebe, Puck Screens, Rezepte und Milch.**

Siehe [Kaffee-Bibliothek](Coffee-Library-de).

## Profile

- **Editor:** Gaggiuino- und GaggiMate-Profile Phase für Phase anlegen, ändern und duplizieren, mit Vorschau, und auf der Maschine speichern.
- **Vorschlag zur Bohne:** ⚠ experimentell, nur Gaggiuino. Ein erstes Profil nach Röstung und Aufbereitung. Prüfe es, bevor du es an die Maschine schickst.
- **Bewährte Profile:** jede Bohne zeigt die Profile, die du mit ihr am besten bewertet hast.

### Zielzeit pro Profil

Manche Profile laufen länger oder kürzer als ein klassischer Espresso. Öffne in der Bibliothek das ⋯-Menü eines Profils, wähle **Zielzeit** und gib ein Zeitfenster in Sekunden ein. Score, Mahlgrad-Empfehlung und geführtes Einwählen richten sich dann danach statt nach 25 bis 35 Sekunden, auch bei früheren Shots. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#zielzeit-pro-profil)

## Statistiken

Score-Verlauf, Kalender, beste Bohnen, Mühlen und Profile, eine Weltkarte deiner Bohnen und ein Vergleich deiner Maschinen. Siehe [Analytics](Analytics-de).

**Erfolge** ist eine Stempelkarte, die sich beim Brühen füllt.

## Wartung

Erinnerungen an Entkalken, Rückspülen, Brühgruppe, Dichtungen, Wasserfilter und Mühlenreinigung, nach Shots oder Tagen, dazu eigene Aufgaben. Für Entkalken und Rückspülen gibt es eine Schritt-für-Schritt-Anleitung. Eine Gaggiuino mit aktueller Firmware meldet beides selbst, und GLP hakt es ab. Auf Wunsch benachrichtigt dich GLP, wenn eine Aufgabe fällig ist.

## Bestellungen und Kiosk

Gäste bestellen Getränke über die [GLP Order Card](https://github.com/mxkissnr/glp-integration/blob/main/DOCS.de.md#order-card) oder ein Tablet im [Kiosk-Modus](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#kiosk-modus), und du arbeitest als Barista die Liste ab. Standardmäßig aus; einschalten mit `enable_orders` in den App-Optionen.

## Maschinen

- **Mehrere Maschinen:** Gaggiuino und GaggiMate nebeneinander, jede mit eigenen Shots, eigener Wartung und eigener Farbe. Bohnen und Mühlen gelten für alle. Siehe [Kompatibilität](Compatibility-de).
- **Firmware-Updates:** installierte Version sehen und ein Update starten. Ist eine Maschine aus, zeigt GLP die zuletzt gemeldete Version.
- **Maschinen-Backups:** Einstellungen und Profile werden täglich und vor jedem Firmware-Update gesichert. Du kannst sie vergleichen und wiederherstellen. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#maschinen-backups)
- **Energie (Gaggiuino):** Verbrauch und Kosten pro Shot, Tag und Woche, wenn die Maschine einen Energiezähler hat. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#energie-und-kosten-pro-shot-gaggiuino)
- **Andere Maschinen:** Jede Firmware kann ihre fertigen Shots an GLP schicken. Siehe [Kompatibilität](Compatibility-de#andere-maschinen).
- **Live-Verbindung:** WebSocket oder, für die Standardmaschine, MQTT, auf Wunsch verschlüsselt (TLS). [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#mqtt-als-live-daten-transport-v2270)

## Home Assistant und KI

- **[GLP-Integration](https://github.com/mxkissnr/glp-integration):** Sensoren, Events und Automationen, dazu die Shot Card und die Order Card fürs Dashboard.
- **Benachrichtigungen:** Maschine bereit, Bohnen werden knapp, Wartung fällig und Bestellungen.
- **KI-Assistenten (MCP):** Claude und andere können deine Shots, Bohnen und alles andere lesen, was die App zeigt, außer Passwörtern und Schlüsseln. Standardmäßig aus; zum Schreiben gibt es einen eigenen Schalter. [Einrichtung](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#ki-assistenten-mcp-server)

## App und Daten

- **Sprachen:** Deutsch, Englisch, Italienisch, Französisch, Spanisch, Niederländisch und brasilianisches Portugiesisch.
- **Darstellung:** hell, dunkel oder automatisch, mit acht Farbschemata. Ein passendes [Home-Assistant-Theme](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#ha-theme) liegt bei.
- **Handy:** läuft in der Home-Assistant-App oder [als eigene App](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#als-app-installieren-pwa) über HTTPS.
- **Backup und Wiederherstellung:** eine ZIP-Datei, mit Vorschau, bevor sich etwas ändert. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#backup--wiederherstellung)
- **Papierkorb:** gelöschte Shots lassen sich 30 Tage lang zurückholen.
- **Shots spenden:** eine anonymisierte Datei deiner bewerteten Shots speichern und selbst posten, um den Score zu verbessern. GLP lädt nichts hoch. [Was in der Datei steht](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#shots-für-die-score-forschung-spenden)
- **Docker:** läuft ohne Home Assistant Supervisor. Siehe [Unterschiede](Configuration-de#docker-standalone-ohne-home-assistant-supervisor).
