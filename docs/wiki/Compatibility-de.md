> **Sprache:** **Deutsch** | [English](Compatibility)

# Kompatibilität

GLP spricht mit der Steuerung, nicht mit der Espressomaschine selbst. Entscheidend ist die Firmware: **Gaggiuino** oder **GaggiMate**. Die Marke der Maschine spielt keine Rolle. Andere Firmware kann [ihre Shots an GLP schicken](#andere-maschinen).

**Getestete Firmware:** GaggiMate v1.9.0 und aktuelle Gaggiuino-Versionen.

## Was mit welcher Firmware geht

| | Gaggiuino | GaggiMate |
|---|---|---|
| Shots kopieren | ✅ | ✅ |
| Live-Werte | ✅ | ✅ |
| Profile anlegen, ändern und löschen | ✅ | ✅ |
| Wasserstand | ✅ | ✅ mit ALBA-Sensor |
| Live-Werte über MQTT | ✅ nur Standardmaschine | ❌ |
| Firmware-Updates aus GLP | ✅ | ✅ ab v1.9.0 |
| Backups der Maschinen-Einstellungen | ✅ ab main-8aaf6f0 | ✅ ab v1.9.0; Wiederherstellen braucht die **Maschinensteuerung** |
| Eigene Aufheizzeit der Maschine | ✅ ab main-12fe499 | ❌ |
| Spülen aus GLP, Brüh-Warnungen beantworten | ❌ | ✅ ab v1.9.0, nur Standardmaschine, nach Einschalten der **Maschinensteuerung** |
| Energie pro Shot, Tag und Woche | ✅ mit Energiezähler | ❌ |
| Bezug aus GLP starten | ❌ | ❌ |

Ein Bezug beginnt immer an der Maschine. GLP erkennt ihn nur.

## Gaggiuino

Du brauchst eine Firmware mit Weboberfläche, also die, die du im Browser öffnest. Ältere Firmware, die nur über USB oder seriell arbeitet, wird nicht unterstützt.

Bestätigte Maschinen: Gaggia Classic (vor 2015) und Gaggia Classic Pro / Evo. Andere Maschinen mit Gaggiuino sollten auch funktionieren.

## GaggiMate

Shots und Live-Werte sind an einer echten Maschine bestätigt. Zum Ausprobieren ohne Maschine gibt es den [Simulator des GaggiMate-Projekts](https://github.com/jniebuhr/gaggimate).

## Andere Maschinen

Eine Maschine mit eigener Firmware kann ihre fertigen Shots an GLP schicken. GLP verbindet sich nie mit ihr.

1. Leg sie unter **Einstellungen → Maschinen** mit dem Typ **Andere Maschine** an.
2. GLP zeigt einmalig einen Token. Trag ihn in der Firmware der Maschine ein, zusammen mit der Adresse von GLP auf Port 8099.

Du bekommst die Shots mit Kurven, Notizen, Statistiken und Wartung. Der Score braucht eine Druckkurve. Live-Ansicht, Profile und Maschinensteuerung gibt es nicht. Der Token wird unverschlüsselt übertragen, nutze ihn also nur im Heimnetz. Für Entwickler: [Format, Regeln und ein Beispiel](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/docs/open-interface/README.md).

## Mehrere Maschinen

Weitere Maschinen fügst du unter **Einstellungen → Maschinen** hinzu, auch gemischt. Wähle oben eine aus, dann zeigen Shots, Statistiken und der Live-Tab diese Maschine. Shots werden von allen kopiert.

Eine ist die Standardmaschine. Nur bei ihr können Live-Werte über MQTT kommen und kannst du aus GLP spülen.

Löschst du eine Maschine, löschst du auch ihre Shots, ihre Wartung und ihre Bestellungen. GLP nennt vor dem Bestätigen die Anzahl.

## Deine Maschine funktioniert auch?

Schreib es in ein [Issue](https://github.com/mxkissnr/gaggiuino-local-profiler/issues), damit andere es wissen. Klappt etwas nicht, hilft die [Fehlersuche](Troubleshooting-de).
