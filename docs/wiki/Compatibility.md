> **Language:** **English** | [Deutsch](Compatibility-de)

# Compatibility

GLP talks to the controller, not to the espresso machine itself. What matters is the firmware: **Gaggiuino** or **GaggiMate**. The brand of the machine makes no difference. Other firmware can [send its shots to GLP](#other-machines).

**Tested firmware:** GaggiMate v1.9.0 and current Gaggiuino releases.

## What works with which firmware

| | Gaggiuino | GaggiMate |
|---|---|---|
| Copy shots | ✅ | ✅ |
| Live values | ✅ | ✅ |
| Create, edit and delete profiles | ✅ | ✅ |
| Water level | ✅ | ✅ with ALBA sensor |
| Live values over MQTT | ✅ default machine only | ❌ |
| Firmware updates from GLP | ✅ | ✅ v1.9.0 or newer |
| Backups of the machine's settings | ✅ main-8aaf6f0 or newer | ✅ v1.9.0 or newer; restoring needs **Machine control** |
| The machine's own warm-up time | ✅ main-12fe499 or newer | ❌ |
| Flush from GLP, answer brew warnings | ❌ | ✅ v1.9.0 or newer, default machine only, after switching on **Machine control** |
| Energy per shot, day and week | ✅ with an energy meter | ❌ |
| Start a brew from GLP | ❌ | ❌ |

A brew always starts at the machine. GLP only detects it.

## Gaggiuino

You need a firmware with the web interface, the one you open in the browser. Older firmware that only works over USB or serial is not supported.

Confirmed machines: Gaggia Classic (before 2015) and Gaggia Classic Pro / Evo. Other machines with Gaggiuino should work too.

## GaggiMate

Shots and live values are confirmed on a real machine. To try it without one, use the [simulator from the GaggiMate project](https://github.com/jniebuhr/gaggimate).

## Other machines

A machine with its own firmware can send its finished shots to GLP. GLP never connects to it.

1. Add it under **Settings → Machines** with the type **Other machine**.
2. GLP shows a token once. Enter it in the machine's firmware, together with the address of GLP on port 8099.

You get the shots with curves, notes, statistics and maintenance. The score needs a pressure curve. There is no live view, no profiles and no machine control. The token travels unencrypted, so use it only in your home network. For developers: [format, rules and an example](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/docs/open-interface/README.md).

## Several machines

Add more machines under **Settings → Machines**, also mixed. Choose one at the top, and shots, statistics and the Live tab show that machine. Shots are copied from all of them.

One is the default machine. Only there can live values come over MQTT and can you flush from GLP.

Deleting a machine also deletes its shots, maintenance and orders. GLP tells you how many before you confirm.

## Your machine works too?

Tell us in an [issue](https://github.com/mxkissnr/gaggiuino-local-profiler/issues), so others know. If something does not work, see [Troubleshooting](Troubleshooting).
