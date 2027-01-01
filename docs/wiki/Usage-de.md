> **Sprache:** **Deutsch** | [English](Usage)

# Verwendung

## Shot-Archiv

![Shot-Ansicht mit Druck, Fluss, Gewicht und Temperatur](images/shots.png)

Neue Shots erscheinen von selbst, bei der Standardmaschine wenige Sekunden nach dem Bezug. Öffne **Shots** und wähle einen aus der Liste. Am Handy öffnest du die Liste über den Menüknopf oben links.

Die Shot-Seite zeigt von oben nach unten:

- **Urteil:** der Score, ein Satz dazu, was du ändern kannst, und der Unterschied zum vorherigen Shot mit demselben Profil
- **Werte:** Dosis, Bezug, Verhältnis und Zeit
- **Chart:** Druck, Fluss, Gewicht und Temperatur; der vorherige Shot erscheint gestrichelt
- darunter Notizen und Bewertung, Kaffee und Prozess

Über der Liste suchst du nach Profil, Bohne oder Mühle und sortierst nach Datum, Score, Bewertung oder Dauer.

### Notizen

Sterne und Geschmack stehen direkt auf der Seite, **Alle Notizen** öffnet den Rest. Einen Speichern-Knopf gibt es nicht: GLP speichert kurz nach dem Tippen und zeigt **Gespeichert** an.

| Feld | Gut zu wissen |
|---|---|
| Bohne | Füllt Mühle, Mahlgrad und Dosis aus früheren Shots dieser Bohne vor |
| Dosis | Nötig für das Verhältnis |
| TDS | Nötig für die Extraktion (EY), gemessen mit einem Refraktometer |
| Geschmack | Verbessert die Mahlgrad-Empfehlung, ändert aber nie den Score |

**↩ Letzten** füllt die Angaben erneut aus; bei einer bekannten Bohne aus deren früheren Shots.

### Eingefrorene Portion bei einem Shot

Hat die Bohne eingefrorene Portionen, wählst du aus, welche du genommen hast, oder "Nicht eingefroren". GLP passt den Restbestand in der [Kaffee-Bibliothek](Coffee-Library-de) an und markiert den Shot mit ❄.

### Shot-Foto

Füge in den Notizen ein Foto hinzu, verschiebe und zoome es und bestätige mit **Übernehmen**. GLP behält das Original, du kannst den Ausschnitt also später mit **Foto zuschneiden** ändern.

### Share-Karte

**Teilen** erzeugt ein Bild des Shots mit Score, Chart und Bohne, quadratisch oder im Story-Format.

### Downloads

Im ⋯-Menü eines Shots findest du:

- **.shot-Datei herunterladen:** der Shot mit allen Kurven im Format von Decent Espresso, zum Beispiel für [Visualizer](https://visualizer.coffee/)
- das Brühprofil des Shots als Datei
- alle Shots als CSV-Tabelle, eine Zeile pro Shot, für Excel oder LibreOffice

## Live-Modus

1. Öffne **Live**. Hat die Maschine einen Schalter in Home Assistant, erscheint der Tab nur, solange sie an ist.
2. Wähle bei Bedarf Bohne, Dosis und Mühle unter **Bezug einstellen**. Felder, die du nicht änderst, bekommen deine Standardwerte für Shot-Notizen. GLP trägt beides am fertigen Shot ein.
3. Starte den Bezug an der Maschine. Chart und Timer laufen von selbst los.
4. Bewerte den Shot danach mit Sternen und Geschmack.

Zwischen den Shots zeigt der Tab Temperatur, Druck, Wasserstand und den Aufheiz-Countdown.

## Vergleichsmodus

1. Öffne einen Shot und klicke auf den Vergleichen-Knopf ⇄.
2. Wähle den zweiten Shot aus der Liste.

Die Seite nennt die Shots A und B, sagt, welcher den höheren Score hat, und listet die Unterschiede bei Rezept, Prozess und Ergebnis auf.

## Extraktion (EY)

EY = (Bezugsgewicht × TDS %) / Dosis

| Farbe | Bereich | Bedeutung |
|---|---|---|
| Grün | 18–22 % | Üblicher Bereich für Espresso |
| Gelb | 16–18 % oder 22–24 % | Leicht unter- oder überextrahiert |
| Rot | unter 16 % oder über 24 % | Deutlich unter- oder überextrahiert |

## Shots löschen

Löschen verschiebt einen Shot in den **Papierkorb** unten in der Shot-Liste. Dort kannst du ihn wiederherstellen oder endgültig löschen. Nach 30 Tagen löscht GLP ihn von selbst.

Ein gelöschter Shot kommt beim nächsten Sync nicht zurück, auch wenn er noch auf der Maschine liegt.
