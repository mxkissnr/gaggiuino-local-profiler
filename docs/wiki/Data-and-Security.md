> **Language:** **English** | [Deutsch](Data-and-Security-de)

# Data & Security

## In short

- Your data stays on your own server. There is no account and no telemetry.
- **Anyone who can reach port 8099 can read, change and delete everything in GLP by default.** Keep the port inside your home network and never forward it to the internet.
- You only use GLP through the Home Assistant sidebar? Then close the port, see below.

## Where your data is

Everything is in the app's `/data` folder and survives updates and restarts.

| File | Contents |
|---|---|
| `glp.db` | Shots, notes, library, maintenance, orders and settings (SQLite database) |
| `bean-images/` | Photos |
| `api_token.txt` | API token |
| `kiosk_key` | Key for the ordering tablet |

For a copy, use **Settings → Data → Backup & Restore**. A Home Assistant backup includes GLP as well.

## Who can reach GLP

- **Through Home Assistant:** Home Assistant has already checked who you are.
- **Directly on port 8099:** every data request needs the API token. GLP hands this token to anyone who can open the port, because the installed app and the Order Card with a direct address need it. So the port is the real boundary, not the token. Under **Settings → Developer** the token stays hidden until you press the eye button.
- **Kiosk:** the tablet link carries its own key, which can only read the menu and the queue and place orders.

### Closing the port

| You want to | Do this |
|---|---|
| use GLP only through Home Assistant | Clear the host port for `8099/tcp` in the app's network settings and restart the app |
| keep a kiosk or an Order Card that is already set up | Set `expose_api_port` to `false`. GLP then gives the token to nobody outside Home Assistant. The page on port 8099 stops working in the browser |

To replace the token, delete `/data/api_token.txt` and restart the app. An Order Card with a direct address then needs the new token.

The details are in the [trust model](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#trust-model).

### More protection

- GLP refuses requests for unknown host names. Add your own domain to `allowed_hosts`, see [Configuration](Configuration#options).
- Backups leave out the API token and the MQTT login unless you include them with a passphrase.
- Downloading Wi-Fi or MQTT passwords and changing the power switch of a machine only work when you open GLP through Home Assistant. In plain Docker, such downloads contain no machine passwords.
- Machine backups never contain Wi-Fi or MQTT passwords, unless you download one from a Gaggiuino as a file; GLP asks first.

## What GLP talks to

| Target | What for |
|---|---|
| Your machines | Shots, live data, profiles |
| Home Assistant | Reads the power switch, turns it on or off, sends notifications |
| GitHub | Checks for updates; downloads the models for photo stickers once |
| Roaster web pages | Only when you import a bean from a link |
| Open Food Facts | Only when you look up a barcode |
| OpenStreetMap | Finds the growing region of a bean on the map |

## Sync

GLP only copies shots from the machine and never deletes any there. It checks at the interval set in `sync_interval`, and on the default machine also right after each brew. Shots you deleted in GLP stay deleted.

## API

All endpoints are described in the [OpenAPI file](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/go/internal/system/openapi.yaml). To report a security problem, please use a [private report](https://github.com/mxkissnr/gaggiuino-local-profiler/security/advisories/new) instead of a public issue.
