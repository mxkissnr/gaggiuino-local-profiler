# GLP open interface, version 0

Send the shots of any espresso machine to GLP. Your firmware makes one HTTP request after each brew; GLP then shows the shot with its curve, notes, bean and statistics like any other.

This page is all you need, and it is written so that you can paste it into an AI coding assistant. [shot.schema.json](shot.schema.json) is the same format as a JSON schema, [esp32-example.ino](esp32-example.ino) a small example.

> **Version 0** can still change while the first projects try it. A change that breaks senders gets a new version in the address.

## What the user does

1. In GLP, open **Settings → Machines**, add a machine and choose the type **Other machine**.
2. Create its token and copy it. GLP shows it once.
3. Enter GLP's address and the token in your firmware's settings.

GLP listens on port 8099 in your home network. In Home Assistant, that port is set under **Settings → Apps → GLP → Configuration → Network**; if you cleared it there, set it again.

Make the address and the token settings of your firmware. Never put a token into source code or a public repository.

## The request

```http
POST http://<glp-address>:8099/api/ingest/v0/shots
Authorization: Bearer <machine token>
Content-Type: application/json
```

```json
{
  "shotId": "7f3a-1042",
  "startedAt": "2026-01-31T08:15:00Z",
  "durationS": 28.4,
  "profileName": "Lever 9 bar",
  "firmware": { "name": "my-controller", "version": "1.2.0" },
  "samples": {
    "timeS": [0, 0.5, 1.0],
    "pressureBar": [0, 1.2, 2.8],
    "flowMlS": [0, 4.1, 3.9],
    "temperatureC": [93.1, 92.8, 92.6],
    "weightG": [0, 0, 0]
  },
  "energyWh": 7.25
}
```

| Field | Required | Meaning |
|---|---|---|
| `shotId` | yes | Your id of this shot, text, 1 to 64 characters. Unique for this machine for ever |
| `durationS` | yes | Length of the shot in seconds, up to 600 |
| `samples.timeS` | yes | Time of every sample in seconds since the start, never decreasing, 2 to 5000 values |
| `samples.pressureBar` | one of these four | Pressure in bar, -1 to 25 |
| `samples.flowMlS` | one of these four | Water flow of the pump in ml/s, -5 to 50 |
| `samples.temperatureC` | one of these four | Water temperature in °C, -10 to 200 |
| `samples.weightG` | one of these four | Weight of the drink in g, -500 to 2000 |
| `startedAt` | no | Start of the shot, ISO 8601 with time zone |
| `profileName` | no | Up to 200 characters |
| `firmware.name`, `firmware.version` | no | Up to 64 characters each |
| `energyWh` | no | Electrical energy the machine used during the shot |

## Rules

- **Leave out what you do not measure.** Never send 0 for a missing sensor: GLP would show it as a real 0. A single failed reading is `null`.
- **Every series has as many values as `timeS`.** Two to ten samples per second are plenty.
- **Send only finished shots**, once the brew has ended. Leave out flushes and cleaning.
- **`shotId` must never repeat.** A counter that starts again after a reset is not enough. Put a random number in front that you create once and store, or use the start time.
- **No clock?** Leave out `startedAt`. GLP then uses the time the request arrived, so send the shot right away.
- **A request holds at most 1 MiB**, and a machine may send 60 per minute.
- **Do not wait for GLP while brewing.** Send after the shot, with a timeout, and never let a failed request affect the machine.

## The answer

| Status | Meaning | What to do |
|---|---|---|
| 201 | `{"status": "stored", "id": 123}` | Done |
| 200 | `{"status": "duplicate", "id": 123}`: GLP already has it | Done |
| 400 | The shot does not match the format; `problems` names every field | Do not repeat, fix the firmware |
| 401 | The token is missing, wrong or was replaced | Tell the user |
| 403 | The machine is disabled in GLP | Tell the user |
| 409 | `shotId` was already used for another shot | Do not repeat, make your ids unique |
| 413 | The request is too large | Send fewer samples |
| 421 | GLP does not know the host name in the address | Use the IP address, or add the name to GLP's `allowed_hosts` setting |
| 429, 5xx, no answer | Temporary | Send the same shot again later |

Repeating is safe: the same shot is stored once, and a shot the user deleted does not come back. Keep an unsent shot and try again, but do not try more than once a minute.

Every answer also has `ignored`, a list of sent fields GLP does not know. If it is not empty, you probably misspelled a name.

## Check your firmware

Add `?dryRun=1` to the address. GLP then stores nothing and answers `{"status": "valid"}` or names every problem at once:

```sh
curl -X POST "http://<glp-address>:8099/api/ingest/v0/shots?dryRun=1" \
  -H "Authorization: Bearer $GLP_TOKEN" -H "Content-Type: application/json" -d @shot.json
```

```json
{
  "error": "The shot does not match the format",
  "problems": [
    { "field": "samples.pressureBar", "message": "must have as many values as timeS (57), got 56; use null for a missing reading" }
  ],
  "ignored": []
}
```

## Security

- The token can only submit shots for its one machine. It cannot read anything or control anything.
- It travels unencrypted over HTTP. Use it in your home network only and do not make GLP's port reachable from the internet.
- If a token got out, create a new one in GLP. The old one stops working at once.

## What works in GLP

Curve, notes, bean, grinder, recipes, maintenance counters and statistics. The score needs a pressure series; without it a shot has no score. There are no live values during the brew yet, and profiles and machine control stay in your firmware.

## A machine whose firmware you cannot change

Write a small bridge program that reads the machine and sends this request. It can run on any computer in the same network.

## Tell us about your project

The code stays in your repository; GLP does not take adapters. With a pull request you can add

- your project to the list below
- an example shot of your machine as `gaggiuino-local-profiler/go/internal/ingest/testdata/shots/<project>.json`. It becomes an automatic test, so we notice when a change in GLP would break your format. Remove anything personal first.

### Compatible projects

None yet. Yours could be the first.
