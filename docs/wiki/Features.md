> **Language:** **English** | [Deutsch](Features-de)

# Features

A short overview. Each entry links to the page with the details.

**On this page:** [Shots](#shots) · [Live](#live) · [Dialing in](#dialing-in) · [Coffee Library](#coffee-library) · [Profiles](#profiles) · [Statistics](#statistics) · [Maintenance](#maintenance) · [Orders and kiosk](#orders-and-kiosk) · [Machines](#machines) · [Home Assistant and AI](#home-assistant-and-ai) · [App and data](#app-and-data)

## Shots

- **Shot archive:** every shot with pressure, flow, weight and temperature curves. Search by profile, bean or grinder, and sort by date, score, rating or duration.
- **Score and advice:** 0 to 100 points and a plain verdict, for example to grind finer. See [Shot Score](Shot-Score).
- **Comparison:** GLP overlays the previous shot with the same profile by itself. You can also pick any two shots and compare them side by side. See [Usage](Usage#compare-mode).
- **Notes:** bean, grinder, grind setting, dose, TDS, taste, drink, stars and a photo. Everything is saved while you type.
- **Several beans in one shot:** up to four, each with its own grams.
- **Sharing and export:** a picture of the shot to share, plus `.shot` and CSV files. See [Downloads](Usage#downloads).

## Live

- **Live view:** pressure, flow, weight and temperature while you brew, with an earlier shot as a reference curve. On a Gaggiuino this is the water temperature; the boiler itself can be hotter.
- **Next shot:** choose bean, dose, grinder and recipe before you brew. GLP writes them onto the finished shot.
- **Quick rating:** stars and a taste tag right after the shot, in two taps.
- **Warm-up:** a countdown until the machine is ready, with a notification if you want one. A Gaggiuino on firmware main-12fe499 or newer supplies its own warm-up time.
- **Power button:** switches the machine through a Home Assistant switch. See [Configuration](Configuration#smart-plug-optional).

## Dialing in

- **Dial-In tab:** the last shots of a bean at a glance, with grind setting, ratio, time and score.
- **Guided dial-in:** ⚠ experimental. Suggests a grind setting, waits for your shot and suggests the next one until it fits.
- **Profile dial-in:** ⚠ experimental. Works the same way, but changes the profile instead of the grind. Gaggiuino profiles only.

Treat the suggestions as a starting point, not a guarantee. [How both work](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#guided-dial-in-wizard)

## Coffee Library

- **Beans:** a shelf with photos, stock, bags, frozen portions and freshness. The app can warn you when a bean runs low.
- **Adding beans:** from a roaster's web page, by scanning a barcode or QR code, or by hand.
- **Flavor wheel and bean comparison:** see a bean's aromas and which of two beans works better for you.
- **Grinders:** with their own grind scale, zero point and burr wear.
- **Baskets, puck screens, recipes and milk.**

See [Coffee Library](Coffee-Library).

## Profiles

- **Editor:** create, change and duplicate Gaggiuino and GaggiMate profiles phase by phase, with a preview, and save them to the machine.
- **Suggestions for a bean:** ⚠ experimental, Gaggiuino only. A first profile based on roast and processing. Check it before you send it to the machine.
- **Proven profiles:** each bean shows the profiles you rated best with it.

### Target time per profile

Some profiles run longer or shorter than a classic espresso. Open a profile's ⋯ menu in the library, choose **Target time** and enter a window in seconds. Score, grind advice and guided dial-in then use this window instead of 25 to 35 seconds, also for earlier shots. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#target-time-per-profile)

## Statistics

Score trend, calendar, best beans, grinders and profiles, a world map of your beans and a comparison of your machines. See [Analytics](Analytics).

**Achievements** is a stamp card that fills up as you brew.

## Maintenance

Reminders for descaling, backflush, group head, gaskets, water filter and grinder cleaning, by shots or days, plus your own tasks. Descaling and backflush come with a step-by-step guide. A Gaggiuino on recent firmware reports both by itself, and GLP marks them as done. If you like, GLP sends a notification when a task is due.

## Orders and kiosk

Guests order drinks from the [GLP Order Card](https://github.com/mxkissnr/glp-integration/blob/main/DOCS.md#order-card) or a tablet in [kiosk mode](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#kiosk-mode), and you work through the queue as the barista. Off by default; turn it on with `enable_orders` in the app options.

## Machines

- **Several machines:** Gaggiuino and GaggiMate side by side, each with its own shots, maintenance and color. Beans and grinders are shared. See [Compatibility](Compatibility).
- **Firmware updates:** see the installed version and start an update. While a machine is off, GLP shows the version it last reported.
- **Machine backups:** settings and profiles are saved daily and before every firmware update. You can compare and restore them. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#machine-settings-backups)
- **Energy (Gaggiuino):** power use and cost per shot, day and week, if the machine has an energy meter. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#energy-and-cost-per-shot-gaggiuino)
- **Other machines:** any firmware can send its finished shots to GLP. See [Compatibility](Compatibility#other-machines).
- **Live connection:** WebSocket, or MQTT for the default machine, on request encrypted (TLS). [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#mqtt-live-data-transport-v2270)

## Home Assistant and AI

- **[GLP integration](https://github.com/mxkissnr/glp-integration):** sensors, events and automations, plus the Shot Card and the Order Card for your dashboard.
- **Notifications:** machine ready, beans running low, maintenance due and orders.
- **AI assistants (MCP):** let Claude and others read your shots, beans and everything else the app shows, except passwords and keys. Off by default; writing needs a separate switch. [Setup](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#ai-assistants-mcp-server)

## App and data

- **Languages:** English, German, Italian, French, Spanish, Dutch and Brazilian Portuguese.
- **Appearance:** light, dark or automatic, with eight color schemes. A matching [Home Assistant theme](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#ha-theme) is included.
- **Phone:** works in the Home Assistant app, or [as an app of its own](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#install-as-an-app-pwa) over HTTPS.
- **Backup and restore:** one ZIP file, with a preview before anything changes. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#backup--restore)
- **Trash:** deleted shots can be restored for 30 days.
- **Donate shots:** save an anonymized file of your rated shots and post it yourself to help improve the score. GLP uploads nothing. [What the file contains](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#donate-shots-for-score-research)
- **Docker:** runs without Home Assistant Supervisor. See [what differs](Configuration#docker-standalone-without-home-assistant-supervisor).
