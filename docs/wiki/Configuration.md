> **Language:** **English** | [Deutsch](Configuration-de)

# Installation & Configuration

> GLP in plain Docker? See [Docker standalone](#docker-standalone-without-home-assistant-supervisor).

## Before you start

You need a machine with Gaggiuino or GaggiMate firmware that Home Assistant can reach over the network. For a Gaggiuino you can test this in the Home Assistant terminal:

```bash
curl http://<machine-ip>/api/system/status
```

## Installation

1. In Home Assistant open **Settings → Apps → App Store**.
2. Click **⋮ → Repositories** and add `https://github.com/mxkissnr/gaggiuino-local-profiler`.
3. Install **Gaggiuino Local Profiler**, start it and click **Open Web UI**.
4. The setup wizard asks for the address of your machine.

## Machines

You add and change machines in GLP under **Settings → Machines**, not in the app options. This also applies to the first one. **Test connection** tells you what is wrong if GLP cannot reach a machine. See [Compatibility](Compatibility).

## Options

These are on the app's configuration page in Home Assistant. The defaults suit most people.

| Option | Description | Default |
|---|---|---|
| `sync_interval` | How often GLP looks for new shots, in minutes (1–60) | `5` |
| `preheat_time` | Warm-up time in minutes (1–120). A Gaggiuino on firmware main-12fe499 or newer uses its own | `20` |
| `enable_orders` | Turns on orders and the kiosk | `false` |
| `debug_logging` | Writes more details to the log | `false` |
| `expose_api_port` | `false` stops GLP from handing out the API token outside Home Assistant. See [Data & Security](Data-and-Security#closing-the-port) | `true` |
| `allowed_hosts` | Your own domains for GLP, separated by commas, for example `glp.example.com`. Only needed behind a reverse proxy; IP addresses and local names always work | empty |

## Smart plug (optional)

Choose the machine's switch from Home Assistant under **Settings → Machines**. GLP then shows a power button at the top, and the **Live** tab only appears while the machine is on.

## Auto-sync

New shots arrive by themselves: on the default machine a few seconds after the brew, on other machines at the latest at the interval set in `sync_interval`. You do not need the GLP integration for this. **↻ Sync** at the top fetches them right away.

If **Settings → Machines** shows **Sync paused**, GLP can no longer match the machine's shot numbers, for example after its SD card was replaced. [What to do](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#sync-paused-new-shots-do-not-arrive)

## Docker standalone (without Home Assistant Supervisor)

For HA Container, HA Core, Unraid, TrueNAS SCALE, Synology and other Docker hosts.

```bash
docker run -d --name glp --restart unless-stopped \
  -p 8099:8099 -v ./data:/data \
  -e TZ=Europe/Berlin \
  ghcr.io/mxkissnr/gaggiuino-local-profiler/amd64:latest
```

On ARM, replace `amd64` with `aarch64` or `armv7`. The `/data` volume holds your shots and library, so keep it. Then open `http://<docker-host>:8099` and add your machine under **Settings → Machines**.

There is also a ready-made [`docker-compose.standalone.yml`](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/docker-compose.standalone.yml). The options from the table above are set as environment variables; see [all variables and what differs from the HA app](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#standalone-docker-installation).

### Logs

The commands assume the container is called `glp` (`docker ps` shows the name).

1. Reproduce the problem.
2. Save the log: `docker logs glp > glp.log 2>&1`

### Debug logs

1. Enable debug logging:
   - **Docker Compose:** add `GLP_DEBUG_LOGGING=true` to a `.env` file next to the compose file, then run `docker compose -f docker-compose.standalone.yml up -d`. With your own compose file, put `- GLP_DEBUG_LOGGING=true` under `environment:`.
   - **docker run:** run `docker rm -f glp`, then start it again with your usual command plus `-e GLP_DEBUG_LOGGING=true` and the same `/data` volume.
2. Reproduce the problem.
3. Save the log: `docker logs glp > glp-debug.log 2>&1`. The extra lines start with `[debug]`.
4. Turn debug logging off again.

Check a log for private details (addresses, host names) before you share it.
