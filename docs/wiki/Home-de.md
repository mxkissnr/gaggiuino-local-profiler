> **Sprache:** **Deutsch** | [English](Home)

# Golden Layer Project (GLP)

*Früher Gaggiuino Local Profiler.*

GLP zeichnet jeden Shot deiner [Gaggiuino](https://gaggiuino.github.io/)- oder [GaggiMate](https://github.com/jniebuhr/gaggimate)-Espressomaschine auf, bewertet ihn und hilft dir beim Einstellen des nächsten. Es läuft als Home-Assistant-App oder in Docker. Deine Shots bleiben auf deinem eigenen Server, und du brauchst kein Konto.

![Shot-Ansicht mit Druck, Fluss, Gewicht und Temperatur](images/shots.png)

[Demo im Browser ausprobieren](https://mxkissnr.github.io/gaggiuino-local-profiler/), mit Beispieldaten.

> **Du brauchst eine Maschine mit Gaggiuino- oder GaggiMate-Firmware oder eine, deren Firmware ihre Shots selbst an GLP schickt.** Mit einer unveränderten Espressomaschine funktioniert GLP nicht. Siehe [Kompatibilität](Compatibility-de).

## Schnellstart

1. Öffne in Home Assistant **Einstellungen → Apps → App Store → ⋮ → Repositories** und füge `https://github.com/mxkissnr/gaggiuino-local-profiler` hinzu.
2. Installiere **Golden Layer Project**, starte die App und klicke auf **Web-Oberfläche öffnen**.
3. Folge dem Einrichtungsassistenten: Gib die Adresse deiner Maschine ein, zum Beispiel `192.168.1.42`, und teste die Verbindung. Noch keine Maschine? Der Assistent kann Demo-Daten laden.
4. Bezieh einen Shot. Er erscheint kurz danach im Tab **Shots**.

Sensoren, Automationen und Dashboard-Karten bekommst du mit der [GLP-Integration](https://github.com/mxkissnr/glp-integration). Ohne Home Assistant Supervisor nimmst du [Docker](Configuration-de#docker-standalone-ohne-home-assistant-supervisor).

## Finde, was du brauchst

| Ich möchte … | Seite |
|---|---|
| sehen, was GLP kann | [Features](Features-de) |
| installieren und Optionen einstellen | [Installation & Konfiguration](Configuration-de) |
| einen Shot lesen, live brühen, Shots vergleichen | [Verwendung](Usage-de) |
| Bohnen, Mühlen und Rezepte verwalten | [Kaffee-Bibliothek](Coffee-Library-de) |
| eine Bohne aus Shop-Seite oder Barcode anlegen | [Bohnen-Import](Bean-Import-de) |
| den Score verstehen | [Shot-Score](Shot-Score-de) |
| die Statistiken verstehen | [Analytics](Analytics-de) |
| Shots exportieren | [Downloads](Usage-de#downloads) |
| meine Maschine und Firmware prüfen | [Kompatibilität](Compatibility-de) |
| ein Problem lösen | [Fehlersuche](Troubleshooting-de) |
| wissen, wo meine Daten liegen und wer sie erreicht | [Daten & Sicherheit](Data-and-Security-de) |
| wissen, wie App, Integration und Karten zusammenspielen | [Architektur](Architecture-de) |

## Was ist neu

Alle Versionen: [Releases](https://github.com/mxkissnr/gaggiuino-local-profiler/releases) oder in der App unter **Einstellungen → Neuigkeiten**.

## Hilfe

- Fragen, Bohnen, Profile: [GLP Discord](https://discord.gg/CbPtWXKRev)
- Fehler und Wünsche: [GitHub Issues](https://github.com/mxkissnr/gaggiuino-local-profiler/issues)
