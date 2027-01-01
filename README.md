<p align="center">
  <img src="gaggiuino-local-profiler/logo.svg" alt="Golden Layer Project" width="660"/>
</p>

<p align="center">
  <a href="https://github.com/mxkissnr/gaggiuino-local-profiler/releases/latest">
    <img src="https://img.shields.io/github/v/tag/mxkissnr/gaggiuino-local-profiler?color=%23f59e0b&label=Version&style=flat-square&labelColor=0b0b0b" alt="Version"/>
  </a>
  <img src="https://img.shields.io/badge/Home%20Assistant-App-41bdf5?logo=home-assistant&style=flat-square&labelColor=0b0b0b" alt="HA App"/>
  <img src="https://img.shields.io/badge/arch-amd64%20%7C%20armv7%20%7C%20aarch64-6b7280?style=flat-square&labelColor=0b0b0b" alt="Architectures"/>
  <img src="https://img.shields.io/badge/Backend-Go-00ADD8?logo=go&style=flat-square&labelColor=0b0b0b" alt="Go backend"/>
  <img src="https://img.shields.io/badge/Built%20with%20AI-Claude%20%2B%20DeepSeek-D97706?style=flat-square&labelColor=0b0b0b" alt="Built with AI: Claude + DeepSeek"/>
  <a href="https://discord.gg/CbPtWXKRev"><img src="https://img.shields.io/badge/Discord-join-5865F2?logo=discord&logoColor=white&style=flat-square&labelColor=0b0b0b" alt="Discord"/></a>
  <img src="https://img.shields.io/badge/license-GPL--3.0-blue?style=flat-square&labelColor=0b0b0b" alt="License GPL-3.0"/>
</p>

<p align="center">
  <strong>Golden Layer Project (GLP)</strong>, formerly Gaggiuino Local Profiler<br/>
  Shot tracking for <a href="https://gaggiuino.github.io/">Gaggiuino</a>- and <a href="https://github.com/jniebuhr/gaggimate">GaggiMate</a>-based espresso machines, and any machine whose firmware sends its shots to GLP.<br/>
  Syncs shots automatically, visualizes extraction profiles and provides a real-time live view — all from Home Assistant.
</p>

<p align="center">
  <img src="gaggiuino-local-profiler/docs/screenshots/shots.png" alt="Shots view with pressure/flow/weight/temperature chart" width="100%"/>
</p>

<p align="center">
  <strong>Try the demo in your browser: <a href="https://mxkissnr.github.io/gaggiuino-local-profiler/">https://mxkissnr.github.io/gaggiuino-local-profiler/</a>, with sample data. Nothing is saved.</strong>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

> [!IMPORTANT]
> **Heads-up — this requires a machine running [Gaggiuino](https://gaggiuino.github.io/) or [GaggiMate](https://github.com/jniebuhr/gaggimate) firmware.** GLP does not work with stock espresso machines. (Other custom firmware can send its shots through the [open interface](docs/open-interface/README.md).) Both are hardware mods (custom controller, pressure/temperature sensors) — Gaggiuino and GaggiMate are both fully supported (see the multi-machine bullet below). These mods aren't limited to one machine brand: **the "type" GLP asks for when you add a machine selects the firmware adapter it talks to, not the physical machine.** Any single-boiler machine with a Gaggiuino or GaggiMate board installed — Gaggia Classic, Rancilio Silvia, Lelit, and others — works identically from GLP's side. If your machine doesn't run either firmware yet, start there first.

> [!NOTE]
> **AI-built project.** Almost all code, tests and documentation are written by AI models — mainly Claude (Anthropic), with DeepSeek in the automated agent pipeline — plus community contributions. A human maintainer sets the scope, reviews every change, tests on real hardware (Gaggia Classic + Gaggiuino) and makes all release decisions. Keep that in mind before installing this on your machine. **armv7 (32-bit ARM) is supported** alongside amd64 and aarch64, though the armv7 image is not regularly tested on real hardware.

## Why GLP?

You love your Gaggiuino or GaggiMate machine, but your shot data disappears into the void? GLP brings live extraction charts, a searchable coffee library and full analytics straight into Home Assistant — completely local, no cloud, no account. From *"what was that bean from last week again?"* to a real shot archive with automatic scoring, compare view and flavor wheel: everything runs on your HA server, and your data stays yours.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Features

- **Multi-machine** - run Gaggiuino and GaggiMate machines side by side from one app instance, each with its own shots, live view (which follows the machine you select) and maintenance, while shared equipment such as the grinder stays global.
- **Open interface** - other machine projects can send their finished shots to GLP straight from their firmware, with one HTTP request per shot ([guide for developers](docs/open-interface/README.md)).
- **Shot archive & live view** - every shot is stored with pressure, flow, weight and temperature curves, and the Live tab streams the current brew, preheat state and machine status straight from the controller. A Gaggiuino that reports its own warm-up time counts down in step with the machine display.
- **Shot score & dial-in help** - an automatic 0-100 score with a plain-language verdict, grind recommendations, and a guided dial-in wizard that tunes grind against a 25-32 s extraction target, or against a target time you set per profile.
- **Shot donations for score research** - save an anonymised file of your rated shots (curves, profile structure, ratings and scores, no names, notes, photos or times) and post it yourself on the GLP Discord to help tune the score.
- **Quick rating** - rate a shot in two taps right after it ends, with stars and a taste tag, in the Live tab or on your newest unrated shot.
- **Shareable addresses** - every view and every shot has its own address you can bookmark, share or reload, and Back closes an open dialog before it leaves the view.
- **Compare mode & ghost curve** - compare any two shots side by side by hand, or let the shot detail auto-compare against the previous shot on the same profile with delta chips and a dashed ghost curve.
- **Coffee library** - beans, grinders, baskets, puck screens, recipes and frozen portions in one catalogue, with roaster URL import, barcode/QR scan and per-entity photos.
- **Grinder scales** - give a grinder a stepped, stepless or dial scale, including dials that read in parts such as number and ticks, rotation.number.click or number plus letter, so grind advice and the guided dial-in count in your grinder's own steps.
- **Bean shelf** - your beans stand as bag photos with a stock bar, with search, filter and sort, and empty or archived beans tidy themselves away.
- **Compare two beans** - put two beans side by side from a bean's menu: a verdict on which one works better for you and why, then results, dial-in on the shared grinder, aromas and bag details next to each other.
- **Multiple beans in one shot** - log a shot with up to four beans and the grams of each; every bag is deducted by its own share, and the largest share is the shot's bean.
- **Proven profiles per bean** - each bean lists the profiles that earned your best ratings on it, lets you pin one, and a new bean gets suggestions from similar beans (roast level, decaf, process) once your own history backs them up.
- **Bean freshness and in-app camera** - each bean's roast level picks its own freshness window (with an optional per-bean "best for use" range and per-level overrides in Settings) next to your low-stock threshold; take photos with a camera inside the app, and re-crop a saved photo later from its uncropped original.
- **Sticker cut-out** - cut a bean photo out as a sticker right in the app, on your own device (the models download once on first use).
- **Analytics** - score trends, a shot calendar heatmap, a month calendar with a photo of each day's bean, a coffee world map, bean/grinder/basket rankings, machine comparison and per-bean dial-in progression.
- **Machine profile editor** - build and edit Gaggiuino and GaggiMate profiles phase by phase with a live preview chart, then send them straight to the machine.
- **Energy per shot** - Gaggiuino machines with an energy meter show how much energy each brew used and, with your electricity price or the machine's, what it cost; Analytics adds up the energy per day and week.
- **Machine settings backups** - Gaggiuino and GaggiMate machines keep a history of their settings and profiles, backed up daily, before firmware updates and on demand; download, upload, compare in plain words and restore any version, without GLP ever storing the Wi-Fi or MQTT passwords.
- **Firmware updates** - see the installed firmware of a Gaggiuino or GaggiMate, get told about a newer one, start the update and follow its progress.
- **Encrypted MQTT connection** - when live data comes over MQTT, GLP can connect to the broker with TLS and checks its certificate.
- **Settings like Home Assistant, and an achievements page** - Settings is a grouped, searchable list with sub-pages, a help card that links the documentation, the Discord community and the issue forms, and a list of the open-source libraries the app is built with; the Achievements page shows your stamp card, and the library saves changes to existing entries by itself.
- **Maintenance tracking** - descaling, backflush, group-head and gasket tasks tracked per machine, with grinder cleaning and burr-wear tracking alongside and a push notification when a task is due.
- **Orders & kiosk mode** - take drink orders from a tablet kiosk page with variants and notes, and watch the barista queue update on its own.
- **Live updates across devices** - an open page picks up a change made on another device within seconds, without a reload.
- **Exports & sharing** - export shots as `.shot` or CSV, or turn any shot into a shareable card.
- **AI assistants via MCP** - optionally expose a built-in Model Context Protocol server so AI assistants can read your shots, beans, maintenance and analytics, with separate opt-ins for write and developer tools. With the write tools on, an assistant can save its analysis to a shot, shown apart from your own notes.
- **Seven languages & themes** - the full UI ships in DE, EN, IT, FR, ES, NL and PT (Brazilian Portuguese), with light/dark/auto themes, eight accent colour schemes and a small holiday decoration in December that you can switch off. Your view, filter and sort choices are synced across devices.

All features in detail: [wiki: Features](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki/Features).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="gaggiuino-local-profiler/docs/screenshots/library.png" alt="Coffee library shelf with bean bags" width="100%"/></td>
    <td width="50%"><img src="gaggiuino-local-profiler/docs/screenshots/bean-sheet.png" alt="Bean detail sheet with stock, bags and flavor wheel" width="100%"/></td>
  </tr>
  <tr>
    <td><img src="gaggiuino-local-profiler/docs/screenshots/flavor-wheel.png" alt="Interactive flavor wheel for a bean" width="100%"/></td>
    <td><img src="gaggiuino-local-profiler/docs/screenshots/analytics.png" alt="Analytics view with interactive coffee world map" width="100%"/></td>
  </tr>
  <tr>
    <td><img src="gaggiuino-local-profiler/docs/screenshots/analytics-machines.png" alt="Analytics machine comparison and dial-in progression in the More insights fold" width="100%"/></td>
    <td><img src="gaggiuino-local-profiler/docs/screenshots/maintenance.png" alt="Maintenance page with a one-line verdict, task rows with progress bars and the maintenance log" width="100%"/></td>
  </tr>
</table>

More in [`docs/screenshots/`](gaggiuino-local-profiler/docs/screenshots/) (Dial-in, Live, Orders, Settings). Regenerated on demand via `node scripts/screenshots.mts`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## The GLP Ecosystem

| Component | Version | Requires |
|---|---|---|
| **GLP App** (this repo) | ![Version](https://img.shields.io/github/v/tag/mxkissnr/gaggiuino-local-profiler?label=&color=22c55e) | Gaggiuino or GaggiMate machine + HA OS/Supervised |
| [**GLP Integration**](https://github.com/mxkissnr/glp-integration)<br/><sub>includes Shot Card + Order Card</sub> | ![Version](https://img.shields.io/github/v/release/mxkissnr/glp-integration?label=&color=22c55e) | App v1.82.7+ · [HACS](https://hacs.xyz) |

Both components are optional — the integration adds HA sensors plus the bundled Shot Card and Order Card.

> **No longer requires ALERTua/hass-gaggiuino** — as of GLP Integration v1.9.0 all machine sensors (temperature, pressure, water level, weight, profiles, switch states) are provided natively.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Installation

<p>
  <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fmxkissnr%2Fgaggiuino-local-profiler">
    <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Add Repository to Home Assistant" height="40"/>
  </a>
</p>

Click the button above to add this repository directly to your Home Assistant — no copy-pasting needed.

### Step 1 — Add this repository to Home Assistant

1. Go to **Settings → Apps → App Store**
2. Click **⋮ → Repositories**
3. Add:
   ```
   https://github.com/mxkissnr/gaggiuino-local-profiler
   ```
4. Search for **Golden Layer Project** and click **Install**

### Step 2 — Install the GLP Integration (recommended)

The [GLP HA Integration](https://github.com/mxkissnr/glp-integration) exposes all app data as native HA sensors — usable in automations, energy dashboards and Lovelace cards. Required for the GLP Shot Card and GLP Order Card.

**Home Assistant 2026.11 or newer:** open **Settings → Marketplace**, search for **Golden Layer Project** (the GLP integration, `glp-integration`) and click **Install** — you land straight in the setup flow, no restart needed. An existing HACS installation is migrated automatically when Home Assistant starts after updating to 2026.11.

**Older Home Assistant versions — install via HACS:** HACS is the community store for Home Assistant — one-time setup guide at [hacs.xyz](https://hacs.xyz) if you don't have it yet.

<a href="https://my.home-assistant.io/redirect/hacs_repository/?owner=mxkissnr&repository=glp-integration&category=integration">
  <img src="https://my.home-assistant.io/badges/hacs_repository.svg" alt="Add GLP Integration via HACS" height="40"/>
</a>

After installing (or if the setup flow did not open), go to **Settings → Devices & Services → Add Integration** and search for **Golden Layer Project**.

### Step 3 — Open the dashboard

Click **Open Web UI** in the app page — or open it directly from your HA sidebar under **GLP**.

### Step 4 — Configure the app

Set your controller's IP/hostname — and, optionally, an HA switch entity to power it on/off — under **Settings → Machines**.

> **Verify connectivity** from the HA terminal:
> ```bash
> curl http://<gaggiuino-ip>/api/shots/latest
> ```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Standalone Docker Install (Unraid, TrueNAS, HA Container, …)

No HA Supervisor, no Home Assistant app store — this is for HA Container/HA Core installs (Unraid, TrueNAS SCALE and similar). GLP already ships as a plain multi-arch image, so it runs like any other Docker app:

```bash
docker run -d --name glp --restart unless-stopped \
  -p 8099:8099 -v ./data:/data \
  ghcr.io/mxkissnr/gaggiuino-local-profiler/amd64:latest
```

Or use the ready-made [`docker-compose.standalone.yml`](gaggiuino-local-profiler/docker-compose.standalone.yml) (`docker compose -f docker-compose.standalone.yml up -d`) — it also documents the optional env vars that replace Supervisor-only app config and HA integration for this install path. Then:

- **GLP Integration** ([Step 2](#step-2--install-the-glp-integration-recommended) above) — auto-discovery needs a Supervisor, so on the config step just enter `http://<docker-host>:8099` manually.
- **Dashboard panel** — no Ingress, so embed it as a normal iframe/Webpage card pointed at `http://<docker-host>:8099` (see [Embed in HA Dashboard](#embed-in-ha-dashboard) below) instead of a sidebar panel.

Full walkthrough, env-var reference and a feature-parity table against the Supervisor-managed app: see [DOCS.md](gaggiuino-local-profiler/DOCS.md#standalone-docker-installation) / [DOCS.de.md](gaggiuino-local-profiler/DOCS.de.md#standalone-docker-installation).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Configuration

| Option | Default | Description |
|---|---|---|
| `sync_interval` | `5` | Auto-sync interval in minutes (1–60) |

Machine host and switch entity are configured in-app under **Settings → Machines**, not here — see [DOCS.md](gaggiuino-local-profiler/DOCS.md#configuration-options) for details.

Updates run through the Home Assistant app store — the app itself only checks and shows whether a newer version is available, it never triggers an install (no elevated Supervisor role required).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Embed in HA Dashboard

Add the profiler as a card in any Lovelace dashboard:

**Webpage Card:**
1. Edit dashboard → **Add Card → Webpage**
2. URL: `/api/hassio_ingress/gaggiuino_local_profiler/`

**Or via YAML:**
```yaml
type: iframe
url: /api/hassio_ingress/gaggiuino_local_profiler/
aspect_ratio: "16:9"
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Architecture

GLP is a Go app with an embedded SQLite database. It talks to the machines directly (REST, WebSocket or MQTT) and serves the dashboard through Home Assistant Ingress. The GLP Integration polls the app for Home Assistant entities and bundles the Shot Card and Order Card.

Diagrams of the ecosystem and the app internals (interactive): [wiki: Architecture](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki/Architecture).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Development at a glance

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/commits-per-repo-dark.svg">
  <img src="docs/dev-stats/commits-per-repo-light.svg" alt="Commits per repo" width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/model-breakdown-dark.svg">
  <img src="docs/dev-stats/model-breakdown-light.svg" alt="AI model breakdown by commits" width="100%">
</picture>

Full numbers (timeline, per-model breakdown, cost estimate) generated live from git history: see [DEVELOPMENT.md](DEVELOPMENT.md).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

<p align="center">
  <a href="https://github.com/mxkissnr/gaggiuino-local-profiler/wiki">Documentation (EN)</a> ·
  <a href="https://github.com/mxkissnr/gaggiuino-local-profiler/wiki/Home-de">Dokumentation (DE)</a> ·
  <a href="gaggiuino-local-profiler/CHANGELOG.md">Changelog</a> ·
  <a href="https://github.com/mxkissnr/gaggiuino-local-profiler/issues">Issues</a> ·
  <a href="DEVELOPMENT.md">Dev Stats</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Community & support

- **Discord:** join the [GLP Discord](https://discord.gg/CbPtWXKRev) for questions, help, sharing shots, beans and profiles, and release announcements.
- **Questions:** ask in [Q&A](https://github.com/mxkissnr/gaggiuino-local-profiler/discussions/categories/q-a).
- **Ideas:** one idea per discussion in [Feature Requests](https://github.com/mxkissnr/gaggiuino-local-profiler/discussions/categories/feature-requests); upvote the ones you want most.
- **Releases:** every release gets a discussion in [Announcements](https://github.com/mxkissnr/gaggiuino-local-profiler/discussions/categories/announcements).
- **Bugs:** open an [issue](https://github.com/mxkissnr/gaggiuino-local-profiler/issues/new/choose) for confirmed bugs and tracked feature requests.
- **Security:** report problems only through a [private security advisory](https://github.com/mxkissnr/gaggiuino-local-profiler/security/advisories/new).
- **Roadmap:** what comes next, and where help is welcome, is on the [roadmap board](https://github.com/users/mxkissnr/projects/2/views/2).

Thanks to everyone who reports bugs, shares ideas and sends pull requests:

<a href="https://github.com/mxkissnr/gaggiuino-local-profiler/graphs/contributors"><img src="https://contrib.rocks/image?repo=mxkissnr/gaggiuino-local-profiler" alt="Contributors" /></a>

## License

GPL-3.0 © 2024–2026 mxkissnr — free to use, fork and modify; any derivative work must remain open source under the same license.

## Acknowledgements

Inspired by [BeanConqueror](https://github.com/graphefruit/beanconqueror) by graphefruit — a fantastic open-source coffee tracking app that pioneered many of the ideas around shot logging and coffee library management that influenced this project.

Built on top of the [Gaggiuino](https://gaggiuino.github.io/) project. The machine sensor integration in glp-integration was inspired by [ALERTua/hass-gaggiuino](https://github.com/ALERTua/hass-gaggiuino) — the original Home Assistant integration for Gaggiuino. Thank you to [@ALERTua](https://github.com/ALERTua) for pioneering the HA connectivity concepts that made this possible.

Thanks also to Caffinnova S.r.l. and the [jniebuhr/gaggimate](https://github.com/jniebuhr/gaggimate) project for their openly documented WebSocket API and shot-history format, which made the GaggiMate adapter possible. The adapter was written from GaggiMate's public protocol documentation — no GaggiMate code is vendored in this repo.

The in-app flavor wheel's category structure follows the SCA (Specialty Coffee Association) / WCR (World Coffee Research) *Coffee Taster's Flavor Wheel* (2016). `public-src/flavor-data.ts` is our own derived dataset (labels in all 7 UI languages — DE, EN, IT, FR, ES, NL, PT — and a German alias table) — no artwork from the original wheel is used or reproduced.

## Disclaimer

GLP is an independent, community-built companion project. It is not officially affiliated with, endorsed by, or supported by the [Gaggiuino](https://gaggiuino.github.io/) firmware project or its maintainers, nor by Caffinnova S.r.l. or the [GaggiMate](https://github.com/jniebuhr/gaggimate) project or its maintainers.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

<p align="center">
  <sub>Built with AI — developed with <a href="https://claude.ai">Claude</a> (Anthropic) and <a href="https://www.deepseek.com">DeepSeek</a>, maintained by a human</sub>
</p>
