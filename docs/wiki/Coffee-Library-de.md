> **Sprache:** **Deutsch** | [English](Coffee-Library)

# Kaffee-Bibliothek

Im Tab **Bibliothek** verwaltest du Bohnen, Mühlen, Siebe, Puck Screens, Milch, Rezepte und Maschinenprofile. Was hier steht, kannst du bei jedem Shot auswählen. Änderungen an bestehenden Einträgen speichert GLP von selbst.

![Kaffee-Bibliothek mit Bohnenkarten](images/library.png)

## Bohnen

Trag eine Bohne von Hand ein oder lass GLP das Formular ausfüllen, siehe [Bohnen-Import](Bean-Import-de). Nötig ist nur der Name. **Speichern und Packung hinzufügen** fragt gleich nach der Packung mit Gewicht und Röstdatum.

Deine Bohnen stehen in einem **Regal** oder in einer kompakten **Liste**:

- Angebrochene Bohnen stehen vorn, danach folgt der übrige Vorrat.
- Leere und archivierte Bohnen wandern nach unten zu **Leer & Archiv**.
- Du kannst nach Bohne, Rösterei oder Herkunft suchen, nach Espresso, Filter oder entkoffeiniert filtern und sortieren.

Tippe auf eine Bohne, um ihre Seite zu öffnen. Dort findest du Packungen und Details, **Shot-Log**, **Neue Packung** und **Einfrieren**. Im ⋯-Menü liegt der Rest, zum Beispiel Bearbeiten, Vergleichen, QR-Code, geführtes Einwählen, Archivieren und Löschen.

![Bohnen-Seite mit Packungen, Bestand und Aktionen](images/bean-sheet.png)

### Archivieren oder löschen

**Archivieren** nimmt eine Bohne aus der Auswahl und aus der Order Card. Ihre Shots und Statistiken bleiben, und **Wiederherstellen** holt sie zurück. GLP bietet das an, wenn eine Bohne leer ist; eine neue Packung mit Bestand holt sie von selbst zurück. Löschen entfernt die Bohne endgültig.

## Packungen und Bestand

Eine Bohne kann mehrere Packungen haben: die aktuelle, volle in der Warteschlange und frühere. Die Reihenfolge der wartenden Packungen änderst du durch Ziehen. Jeder Shot mit Dosis wird von der aktuellen Packung abgezogen. Stimmt der Bestand nicht, hilft **Bestand anpassen** oder **Als leer markieren**.

### Frische

Das Abzeichen an der Bohne zeigt die Tage seit der Röstung und ob der Kaffee noch ausgast, auf dem Höhepunkt ist oder nachlässt. Die Grenzen änderst du unter **Einstellungen → Bohnen-Frische**, auf Wunsch je Röstgrad. Eine einzelne Bohne kann einen eigenen besten Zeitraum haben. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#bohnen-frische)

### Portionen einfrieren

**Einfrieren** legt eine oder mehrere abgewogene Portionen einer Packung an, auch rückwirkend. Gefrorener Kaffee altert mit einem Zwanzigstel der normalen Geschwindigkeit: 20 Tage im Gefrierfach zählen wie einer. Jede Portion zeigt ihr eigenes Alter. Du kannst eine Portion später einer anderen Packung zuordnen. Taue Portionen einzeln auf und [wähle die Portion beim Shot aus](Usage-de#eingefrorene-portion-bei-einem-shot).

Eine Bohne mit eingefrorenen Portionen zeigt, wie viel lose und wie viel eingefroren ist. Der Bestandsbalken umfasst beides: lose in der Akzentfarbe, eingefroren in Eisblau. Unberührte Packungen gehören nicht dazu, sie stehen weiter als voll da.

## Was GLP über eine Bohne lernt

| Anzeige an der Bohne | Nötig dafür |
|---|---|
| Durchschnittliche Sternebewertung | ein bewerteter Shot |
| Zuletzt genutzte Mühle mit Mahlgrad | ein Shot mit Notizen |
| Beste Mühle mit Mahlgrad, nach Ø Score | 3 Shots mit derselben Kombination |
| Bewährte Profile, nach Sternen | 3 bewertete Shots mit demselben Profil, im Schnitt 4 Sterne |

Du kannst ein Profil auch selbst anpinnen. Hat eine Bohne noch keine bewährten Profile, bekommt sie Vorschläge von ähnlichen Bohnen.

**Brühempfehlung:** Temperatur und Verhältnis, die du bei einer Bohne einträgst, werden zum Zielwert für ihren [Score](Shot-Score-de).

**Vergleichen** stellt zwei Bohnen nebeneinander: Ergebnisse, Mahlgrad, Aromen und Preis pro Shot.

**Gemischte Shots:** Ein Shot kann bis zu vier Bohnen enthalten, jede mit eigener Grammzahl. Von jeder Packung wird ihr Anteil abgezogen. In die Werte einer einzelnen Bohne zählen gemischte Shots nicht.

## Aromen

Geschmacksnoten erscheinen auf einem Aroma-Rad nach dem Vorbild des Coffee Taster's Flavor Wheel von SCA und WCR. Tippe auf der Bohnen-Seite auf das kleine Rad, um das große zu öffnen, und auf einen Abschnitt, um hineinzuzoomen. Noten, die das Rad nicht kennt, stehen darunter.

![Interaktives Aroma-Rad einer Bohne](images/flavor-wheel.png)

## Fotos und Sticker

Wähle ein Foto aus oder nimm eins auf; die Kamera braucht HTTPS. GLP behält das Original, du kannst es also später neu zuschneiden.

**Als Sticker freistellen** entfernt den Hintergrund. Das passiert in deinem Browser, das Foto wird nirgends hochgeladen. Beim ersten Mal lädt GLP die Modelle dafür von GitHub (etwa 60 MB). [Ohne Internet](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#features) kannst du sie von Hand ablegen.

## Mühlen

Eine Mühle kann Mahlwerk-Typ, Kaufdatum und Foto haben. Drei Angaben helfen bei Mahlgrad-Empfehlung und Wartung:

- **Mahlgrad-Skala:** sagt GLP, welche Einstellungen es gibt: Klicks, stufenlos oder eine Skala wie `8.3` oder `1.2.3`. **Übliche Aufteilung** füllt gängige Skalen aus. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#mahlgrad-skalen)
- **Nullpunkt:** trag nach dem Reinigen oder Justieren den neuen ein. GLP rechnet frühere Einstellungen um, damit die Empfehlung weiter passt.
- **Mahlscheiben-Verschleiß:** zählt Shots und Gramm seit dem letzten Wechsel. **Mahlscheiben erneuert** beginnt wieder bei null.

## Siebe, Puck Screens, Milch und Rezepte

- **Siebe** haben Wandtyp und Form, **Puck Screens** eine Dicke. Beides kannst du beim Shot auswählen, und [Analytics](Analytics-de) vergleicht sie.
- **Milch** kannst du beim Shot auswählen.
- **Rezepte** speichern Dosis, Bezug, Zeit, Wasser und Schritte, auch für V60, AeroPress, French Press, Mokkakanne und Cold Brew.

## Maschinenprofile

Der Tab **Profile** zeigt die Profile der ausgewählten Maschine. Dort kannst du sie anlegen, ändern, duplizieren und löschen. Siehe [Features](Features-de#profile) und den [Profil-Editor](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.de.md#maschinenprofil-editor).
