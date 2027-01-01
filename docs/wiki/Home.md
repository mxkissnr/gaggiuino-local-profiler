> **Language:** **English** | [Deutsch](Home-de)

# Golden Layer Project (GLP)

*Formerly Gaggiuino Local Profiler.*

GLP records every shot of your [Gaggiuino](https://gaggiuino.github.io/) or [GaggiMate](https://github.com/jniebuhr/gaggimate) espresso machine, scores it and helps you dial in the next one. It runs as a Home Assistant app or in plain Docker. Your shots stay on your own server, and you need no account.

![Shots view with pressure, flow, weight and temperature](images/shots.png)

[Try the demo in your browser](https://mxkissnr.github.io/gaggiuino-local-profiler/) with sample data.

> **You need a machine with Gaggiuino or GaggiMate firmware, or one whose firmware sends its shots to GLP itself.** GLP does not work with an unmodified espresso machine. See [Compatibility](Compatibility).

## Quick start

1. In Home Assistant open **Settings → Apps → App Store → ⋮ → Repositories** and add `https://github.com/mxkissnr/gaggiuino-local-profiler`.
2. Install **Golden Layer Project**, start it and click **Open Web UI**.
3. Follow the setup wizard: enter the address of your machine, for example `192.168.1.42`, and test the connection. No machine yet? The wizard can load demo data.
4. Pull a shot. It appears in the **Shots** tab shortly after.

To get sensors, automations and dashboard cards as well, install the [GLP integration](https://github.com/mxkissnr/glp-integration). Without Home Assistant Supervisor, use [Docker](Configuration#docker-standalone-without-home-assistant-supervisor).

## Find what you need

| I want to … | Page |
|---|---|
| see what GLP can do | [Features](Features) |
| install it and set the options | [Installation & Configuration](Configuration) |
| read a shot, brew live, compare shots | [Usage](Usage) |
| manage beans, grinders and recipes | [Coffee Library](Coffee-Library) |
| add a bean from a shop page or barcode | [Bean Import](Bean-Import) |
| understand the score | [Shot Score](Shot-Score) |
| understand the statistics | [Analytics](Analytics) |
| export shots | [Downloads](Usage#downloads) |
| check my machine and firmware | [Compatibility](Compatibility) |
| solve a problem | [Troubleshooting](Troubleshooting) |
| know where my data is and who can reach it | [Data & Security](Data-and-Security) |
| know how app, integration and cards fit together | [Architecture](Architecture) |

## What's new

All versions: [Releases](https://github.com/mxkissnr/gaggiuino-local-profiler/releases), or in the app under **Settings → What's New**.

## Help

- Questions, beans, profiles: [GLP Discord](https://discord.gg/CbPtWXKRev)
- Bugs and feature requests: [GitHub issues](https://github.com/mxkissnr/gaggiuino-local-profiler/issues)
