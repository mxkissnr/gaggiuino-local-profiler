# Golden Layer Project (GLP)

*Formerly Gaggiuino Local Profiler.*

Shot tracking for espresso machines: [Gaggiuino](https://gaggiuino.github.io/), [GaggiMate](https://github.com/jniebuhr/gaggimate) and any machine whose firmware sends its shots to GLP.

**Full documentation:** [github.com/mxkissnr/gaggiuino-local-profiler/wiki](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki)

**Tested firmware:** GaggiMate v1.10.0 and current Gaggiuino releases.

## Architecture — how the components work together

The GLP (Golden Layer Project) ecosystem consists of two installable pieces — the app and the integration, which bundles the Shot Card and Order Card — that build on each other:

```
  Gaggiuino Machine
  └─ /api/shots          (shot history)
  └─ /api/system/status  (live brew data)
  └─ /api/system/info    (firmware version)

  GaggiMate Machine
  └─ ws://<host>/ws              (live status, profiles)
  └─ /api/history/*.slog         (shot history)
         │
         │  sync every N min + live polling during brew
         │  (WebSocket by default, or MQTT — see below)
         ▼
  ┌──────────────────────────────────┐
  │         GLP App                  │  ← this app
  │  Go server, port 8099            │
  │  stores data in /data/glp.db     │
  │  REST API + web UI               │
  └────────┬─────────────────────────┘
           │                    ▲
           │  polls             │  HA Ingress (browser, authenticated)
           │  /api/status       │  direct port 8099 (integration, cards)
           │  /api/shots        │
           │  /api/preheat      │
           │  /api/maintenance  │
           │  /api/orders †     │
           ▼                    │
  ┌─────────────────────────────────────────────────────────┐
  │  GLP HA Integration  (custom component)                 │
  │  creates sensors, fires HA events                       │
  │  bundles both cards — no separate card install          │
  │  ┌───────────────────────┐   ┌───────────────────────┐  │
  │  │ GLP Shot Card         │   │ GLP Order Card        │  │
  │  │ machine status,       │   │ customer ordering,    │  │
  │  │ last shot summary,    │   │ order status,         │  │
  │  │ preheat progress      │   │ shot summary on done  │  │
  │  └───────────────────────┘   └───────────────────────┘  │
  └─────────────────────────────────────────────────────────┘
           │          sensor attrs → both cards auto-detect switch_entity
           ▼
    HA sensors, automations, energy monitoring, …

† requires enable_orders: true in app configuration
```

Optionally, an AI assistant can connect as an MCP client to the app's `/api/mcp` endpoint (opt-in) to query shot history, the coffee library and analytics.

### GLP App (this repo)

The central piece. It syncs shot history from Gaggiuino and GaggiMate machines, stores it in a local SQLite database (`/data/glp.db`), and serves:
- A web UI accessible via HA Ingress (the ☕ panel icon in the HA sidebar)
- A REST API on port 8099 consumed by the integration and the Lovelace cards

### GLP HA Integration

A custom component that polls the app every 60 s. It exposes all GLP data as native HA sensors — shot count, last shot profile, score, duration, weight, maintenance status, preheat state, etc. — so they can be used in automations, energy dashboards, and Lovelace dashboards.

Install via the Marketplace (HA 2026.11+) or HACS: [github.com/mxkissnr/glp-integration](https://github.com/mxkissnr/glp-integration)

**The integration bundles the GLP Shot Card and GLP Order Card** — no separate card download. Installing/updating the integration (Marketplace or HACS) registers both automatically as dashboard resources; add a `type: custom:glp-card` or `type: custom:glp-order-card` card to your dashboard.

**Shot chart as a picture.** `GET /api/shots/<id>/chart.png` returns a shot's pressure, flow, weight and temperature curves as a 960x480 PNG (optional `?lang=` sets the language of the axis labels and legend), for example for a dashboard picture or a phone notification image.

#### Shot Card (bundled)

A custom Lovelace card that displays machine status, last shot summary, preheat progress, a power button and a **profile selector**. It talks to port 8099 directly and reads the `switch_entity` from the `machine_status` sensor attribute (set automatically by the integration) — no manual card configuration needed.

The profile selector reads and writes `select.gaggiuino_profiler_profile`, provided natively by the GLP Integration (v1.9.0+). The selector is automatically hidden when the entity is not present.

#### Order Card (bundled)

A customer-facing Lovelace card for the order system. Customers browse the drink menu, place an order and track its status in real time. When the barista marks an order as done, the card shows the shot summary with a pressure sparkline. Requires `enable_orders: true` in the app configuration.

Bean variants come from the coffee library via `/api/orders/active-beans`: only beans that are actually still in stock are offered (remaining = bag stock minus the doses logged in shot annotations), and each bean carries its customer-facing description (taste notes, origin, processing) so the card can show what characterizes the coffee. Blend beans carry their full multi-origin data as `origins[]` (`{code, percent?}`) alongside the legacy single-string `origin`, so a Card version that supports it can render all of a blend's countries. A bean can also be manually excluded from the picker without deleting it or touching its stock — see the archive/restore toggle in the Coffee Library below.

**Stable order-to-bean attribution (backend, v2.21.0+):** `POST /api/orders` accepts an optional `beanId`, resolved server-side against the library's actual beans (a stale or unknown id becomes `null` rather than failing the order), and returns it on the order going forward (#563). ⚠ This is a backend/data-model fix only — no UI in this app or the Order Card currently displays or edits `beanId`; it exists so orders carry a stable bean reference for whichever release starts using it.

### Kiosk mode

A self-contained ordering page for a tablet that stays on the table: a guest enters a name, picks a drink plus optional variants and a note, places the order and sees a confirmation with the estimated time. Six seconds after an order the page resets to the name step, ready for the next guest.

Next to the order flow, a queue panel lists the active orders (waiting / being prepared) with their estimated times and refreshes every 8 seconds; the menu and the open/closed state refresh every 30 seconds.

Reachable at `kiosk.html` — through the Ingress prefix on Home Assistant, or at `http://<host>:<port>/kiosk.html` on a standalone Docker install; the old `/ui/kiosk` address redirects there. The page follows the app's light/dark theme and language (the app's stored choice, otherwise the system/browser setting, falling back to English), and `?eink=1` switches it to a high-contrast black/white mode without animations for e-ink tablets. It needs the ordering feature to be enabled (`enable_orders: true`); without it the page shows a "not enabled" banner. No separate login is required.

The page needs no separate login. **Orders → Kiosk link and notifications** shows a ready-made link for the tablet: `http://<host>:8099/kiosk.html#key=<key>`. Open it once on the tablet — the page stores the key and removes it from the address bar, so it is not left visible on a device that sits in the open. That key is a second, separate credential: it only allows reading the menu and the order queue and placing an order (`GET /api/menu`, `GET`/`POST /api/orders`, `GET /api/orders/settings`, `GET /api/orders/queue-eta`). Nothing else — no settings, no menu edits, no order status changes, no backup — works with it. "New link" replaces the key; the link already on the tablet stops working immediately, and the kiosk page then says the link was renewed.

⚠ A kiosk key is not a lock on the install. With `expose_api_port` left at its default, `GET /api/token` still hands the full API token to anyone who can reach port 8099 on your LAN (see [the trust model](#trust-model)), so the kiosk key only saves the tablet from holding that bigger token — it does not stop a LAN user from obtaining it. A genuinely locked-down kiosk therefore needs `expose_api_port: false`: HA keeps working through Ingress and the integration proxy, the kiosk link keeps working on the direct port because a request carrying the kiosk key is authenticated by that key and not by `/api/token`, and the installable PWA on the direct port then has no token at all (it shows the "direct port access is off" notice).

### API token

All components authenticate automatically via a shared token:

1. The app generates a random 64-character token at first start and stores it in `/data/api_token.txt`.
2. `GET /api/token` returns the token to any caller that can reach the port, rate-limited per source address (10 requests per minute for direct-port callers, 120 via HA Ingress, where every request shares the Supervisor's address). See the trust model below for why (#533) — this is the default; the `expose_api_port` option can turn it off for non-Ingress callers.
3. The browser UI reads the token via `/api/token` on startup (the request goes through the Supervisor) and includes it as an `X-GLP-Token` header on all subsequent requests.
4. Requests coming through HA Ingress bypass the token check entirely — HA already authenticated the user.
5. **GLP Order Card in direct-URL mode** (`glp_url` configured): set `glp_token: <your-token>` in the card YAML. Copy the token from **Settings → Developer → API Token** in the app UI. It is hidden there until you press the eye button; **Copy** works without showing it.

No manual configuration is required for the HA Ingress path. To rotate the token, delete `/data/api_token.txt` and restart the app.

The app-wide request limit (600 requests per minute by default, separate from the `/api/token` limit) is counted per Home Assistant user for requests through HA Ingress when the Supervisor forwards the user header; without that header those requests fall back to one shared Supervisor bucket.

#### Trust model

The API token grants full API access — including `/api/restore`, which wipes and replaces the entire database.

`/api/token` serves the token to **any caller that can reach the port** (rate-limited to 10 requests per minute per source address). Being able to reach port 8099 is therefore the actual security boundary — token auth is not a second boundary within your LAN. Treat exposure of this port the way you would treat exposure of the database itself, and never forward it beyond your local network.

This is a deliberate trade-off (#533). Direct-port access is how the installable PWA and the Order Card's direct-URL mode work, and neither has another way to obtain a token: the UI has no token input, and the token is no longer cached in the browser. Restricting the endpoint to Supervisor-internal callers (as #276 did) left those clients working only as long as they still held a token cached from before that change — when that copy was removed in v2.19.1, direct-port access broke outright.

**The app maps port 8099 to your host by default** (`ports: 8099/tcp: 8099` in `config.yaml`), even if you only ever use HA Ingress and never touch the PWA or the Order Card's direct-URL mode. If that's you, the port being open buys you nothing and, per the trust model above, is equivalent to exposing your whole GLP database (and machine control) to your LAN. To close it: **Settings → Apps → GLP → Configuration → Network**, and clear/disable the host port for 8099/tcp, then restart the app. Only leave it mapped if you actually use the PWA or a direct-URL Order Card.

For the Order Card in direct-URL mode you still copy the token once from **Settings → Developer → API Token** into the card YAML; nothing about that flow changed.

**What the token alone does not allow.** In the Home Assistant app, four things need GLP opened through Home Assistant, because anyone on the LAN can fetch the token: downloading a machine settings backup with its Wi-Fi and MQTT passwords, including the MQTT login in a GLP backup, applying the MQTT broker to the machine, and changing a machine's switch entity. A restore over the direct port keeps the switch entities this install already uses. A standalone Docker install has no Home Assistant session to check, so only the first of these is restricted there; the settings backup then never contains passwords.

**A lighter alternative: `expose_api_port: false` (#803).** Unmapping the port entirely (above) closes everything on it. If you'd rather keep the port mapped — say, for a direct-URL Order Card that's already set up — but stop new/unknown callers on your LAN from fetching a token in the first place, set this app option to `false` instead. `GET /api/token` then returns `403` for any request that didn't arrive via HA Ingress; the Ingress panel is unaffected and keeps working exactly as before. Direct-port sessions still reach the app itself, but every data request fails with `401` — since #807 the app says so instead of showing a bare status code: an in-view notice on the Shots view and a dismissible banner on every other view explain that direct-port access is turned off and link to Settings.

Be precise about what this does and doesn't close:

- It only gates `GET /api/token` itself. It does not unmap port 8099, and it does not affect any other endpoint — a request that already carries a valid `X-GLP-Token` header (e.g. one copied earlier into an Order Card's YAML) still works, from anywhere that can reach the port. Do not describe this option as making the token endpoint "authenticated" or "protected" in general; it closes one specific way of *obtaining* a token, not general API access.
- It closes the endpoint against your **LAN**, not against the Supervisor's ingress proxy. Only the Supervisor's ingress proxy address (`172.30.32.2`) counts as Ingress — see `go/internal/auth`. Other apps on the Supervisor network are treated like any other non-Ingress caller.
- **Direct-port browser access to the app UI stops working entirely** once this is off — any browser opening `http://<host>:8099` directly, not just the installed PWA (the PWA is just the installed form of that same UI), fails to get a token on load and every subsequent API call then 401s. **First-time setup of the Order Card's direct-URL mode** breaks too, for the same reason: neither has any other way to authenticate. An Order Card that already has `glp_token` set in its YAML from before keeps working, since that's just an `X-GLP-Token` header on a different endpoint — only *obtaining* a new token requires direct-port access. Only HA Ingress access remains functional.

Default is `true` (unchanged, open behaviour) — every existing install keeps working exactly as it does today; you have to turn this off explicitly.

All persistent data is stored in SQLite (`/data/glp.db`) with WAL journal mode enabled — writes are crash-safe by default, with no half-written state possible.

### API spec

A machine-readable OpenAPI 3.0.3 specification of all endpoints is served at `GET /api/openapi.json` (needs the `X-GLP-Token` header like every other API route, or an HA Ingress session) and committed as [`openapi.yaml`](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/go/internal/system/openapi.yaml) in the repository. You can paste the URL or the file into [Swagger Editor](https://editor.swagger.io/) to browse the full API.

## AI assistants (MCP server)

GLP ships an optional [Model Context Protocol](https://modelcontextprotocol.io/) endpoint at `http://<ha-host>:8099/api/mcp`, so AI assistants such as Claude Code, Claude Desktop or any other MCP client can read your shot history, curves, the bean library, maintenance and analytics. It is **off by default** — turn it on in **Settings → Developer → "AI assistants (MCP)"**, which works the same under Home Assistant, direct-port access and standalone Docker. It never starts a brew, switches anything or changes profiles on the machine: brewing, power and profiles stay with the app and with Home Assistant's own MCP server, which is what covers entities and services. The one effect on the machine: with **Machine control** on, marking backflush or descaling done with `mark_maintenance_done` also resets a GaggiMate's own counter, see **Machine control (opt-in)**. Changes apply on the next request — no restart.

### Authentication

The endpoint uses the same `X-GLP-Token` header as the REST API — see [API token](#api-token) above for how to find it (**Settings → Developer → API Token**). Port 8099 must be reachable from the computer running the assistant.

### The three levels

The read-only tools come with the main switch. The write tools have their own switch in the same Settings card; the developer tools only exist in a dev-channel build, so their switch is hidden otherwise. The write and developer tools only register when MCP is on too.

| Level | Setting | Tools |
|---|---|---|
| Read-only (comes with the main switch) | — | `list_shots`, `get_shot`, `compare_shots`, `list_beans`, `get_library`, `get_maintenance_status`, `get_machine_status`, `get_analytics_summary`, `read_app_data` |
| Write | Write-tools switch | `annotate_shot`, `set_known_grind`, `mark_maintenance_done` — these change your data |
| Developer | Developer-tools switch (dev-channel builds only) | `get_shot_raw`, `explain_score`, `export_shots_dataset`, `get_diagnostics`, `get_preheat_history`, `get_perf_stats` — larger outputs, including the app's recent log lines (credentials and machine addresses masked); `get_perf_stats` reports the running install's API response times per route, memory, database size and requests per minute to each machine |

The server also offers two prompts that hand the assistant a ready-made plan: `dial_in_bean` and `analyse_shot`.

### Reading everything else

`read_app_data` reads what the other tools do not cover, as the app's own API returns it: machine profiles and settings, the firmware version (the last known one while the machine is off), the maintenance log, orders, achievements, the statistics pages, backups and the app's settings. It can only read. Long lists come in parts.

Passwords, tokens, user names of connections, machine addresses and the Home Assistant user ids and notification devices on orders read `[hidden]`. The assistant cannot fetch the API token, the kiosk key, whole backups, the database or images. Everything else, such as your notes and the names on orders, goes to the assistant and so to its provider when you use it.

### Setting a shot's bean and dose

With the write tools on, an assistant can also set which bean a shot used and how much of it, again with `annotate_shot` (`bean_id` and `dose_g`). The bean is chosen by its library id (from `list_beans`), so the bag's stock, the shot's bean age and the per-bean statistics update exactly as when you pick the bean in the app. An unknown bean is rejected, and so is a dose that is not above 0 g and at most 100 g. A shot with several beans keeps its beans and dose; change those in the app.

### Saving an analysis to a shot

With the write tools on, an assistant can save its analysis of a shot with `annotate_shot` (`analysis`, up to 4000 characters, and `analysis_source`, the name it gives itself). The shot page shows it as **AI analysis** in the Notes & Rating card, apart from your own notes, with that name and the date; a tap opens the full text, where you can also delete it. A shot holds one analysis, a new one replaces it. GLP cannot check the name. The analysis never changes your notes, rating, taste tag, the score or the grind advice. It is part of a backup, but not of the CSV, `.shot` or shot donation files.

### Dev-channel score experiments

Dev-channel builds show two extra controls in **Settings → Developer → Dev Tools**. **Score model** picks which registered scoring model the app shows: `classic` is the normal score; `adherence` is an experiment that adds a pressure adherence part (the mean deviation of the shot's pressure from the profile's target pressure in its pressure phases: 0 bar scores 100, 3 bar or more scores 0, weight 15) and scores shots without target pressure data exactly like `classic`. Switching reloads the app, and scores are recomputed when they are next read. A stable build always uses `classic`, whatever is stored. **Blind rating** hides a shot's score and verdict in the shot list and the shot detail until the shot has a star rating; statistics are unchanged. In the developer tools, `explain_score` and `export_shots_dataset` return every registered model's score side by side (`model_scores`) together with the active `score_model`. With `adherence` active, `explain_score` lists the `pressure_adherence` part with its mean deviation and sample count, or says why it was left out. For every shot, `explain_score` also returns a `control` object describing what the shot's profile controlled: the stop mode (`weight`, `time`, `water` or `none`) with its target and where it was read, the result that stop leaves free (`time` for a weight stop, `yield` for a time or water stop), the profile's recipe and, per phase, the controlled and the free variable with the phase's target, limit, stop conditions and times; `source` says whether the phases were read from the embedded profile (`profile`), matched to the embedded profile's phases along the target curves (`matched`, for older shots without recorded phase numbers) or inferred from the target curves (`inferred`). `export_shots_dataset` rows carry `stop_mode`, `free_result` and `phase_control` (the phases' control types in order, for example `flow,pressure,pressure,flow`), and `profile_name` falls back to the embedded profile's name. No score uses these fields yet.

### Setup: Claude Code

```bash
claude mcp add --transport http glp http://<ha-host>:8099/api/mcp --header "X-GLP-Token: <token>"
```

### Setup: Claude Desktop

Claude Desktop speaks stdio, so bridge it to the endpoint with [`mcp-remote`](https://www.npmjs.com/package/mcp-remote); add this to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "glp": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "http://<ha-host>:8099/api/mcp", "--allow-http", "--header", "X-GLP-Token:${GLP_TOKEN}"],
      "env": { "GLP_TOKEN": "<token>" }
    }
  }
}
```

### Other clients

Any MCP client that supports Streamable HTTP with a custom header works — point it at `http://<ha-host>:8099/api/mcp` and send the `X-GLP-Token` header.

### Security

The token grants the same access as the REST API, so treat the endpoint like the API itself (see [Trust model](#trust-model)). Only enable the write and developer tools when you actually need them. The developer tools can return the app's recent log lines — tokens in the log are masked.

## Quick start

Start the app, then set your Gaggiuino controller's IP/hostname (and, optionally, an HA switch entity to power it on/off) under **Settings → Machines** — the default machine (#1) is configured the same way as any additional machine, entirely in-app; there's no app option for this.

Verify connectivity from the HA terminal:
```bash
curl http://<gaggiuino-ip>/api/shots/latest
```

## Install as an App (PWA)

GLP can be installed as a standalone app (own icon, no browser address bar) when you open it directly — not through the Home Assistant dashboard/Ingress panel:

- **Android (Chrome)**: open the menu (⋮) → **Install app** (Chrome may also show an install banner automatically).
- **Desktop (Chrome/Edge)**: click the install icon in the address bar, or menu → **Install GLP…**.
- **iOS (Safari)**: tap the Share icon → **Add to Home Screen**.

Two important limitations:

- **Requires HTTPS.** Service workers need a secure context — a plain `http://` address on your LAN is not enough, even if you access GLP directly on its own port. You'll only get the install option if GLP sits behind your own HTTPS reverse proxy (or on a host Chrome otherwise treats as secure, like `localhost`).
- **Does not work through the HA Companion App / Ingress panel — by design.** GLP loads through Ingress there, and the manifest link + service worker registration are deliberately never sent to Ingress requests (see below). Inside the Companion App, GLP keeps running exactly as it does today: a normal embedded panel, no install prompt, no offline shell. This is intentional, not a bug — an earlier attempt at PWA support (v1.102.0) registered its service worker unconditionally and broke the Companion App's live shot graph; this version fixes that class of bug at the source instead of trying to detect it client-side.

### Layout

Desktop shows a horizontal **topbar tab row** (Shots / Live / Library / Analytics / Dial-In / Maintenance / Achievements / Orders, each with an inline icon and a raised active surface, followed by the Settings gear; tabs that don't fit move into a **More** menu at the end of the row, and the current page's tab always stays in the row), the shot list panel, and the content area below. **This replaces v2.6.0's collapsible left navigation rail**, which was removed again after real Home Assistant Ingress testing showed it stacking a second left-hand menu on top of Ingress's own sidebar — if you liked the rail, please comment on the repo. The multi-machine switcher and machine online-dot/name sit in the topbar next to the tabs, next to a small **animated machine icon** reflecting the active machine's live state (heating/hot/idle/brewing/steaming) at a glance on every tab, followed by the last sync time (or how long the machine has been on), the power toggle and the **↻ Sync** button, on phones too (when the bar runs short of room, and always below 1000 px, the sync time moves into the status dot's tooltip and Sync shows as its ↻ icon only, before any tab moves into More). The shot list panel only appears on the Shots page: it is open when you open Shots and stays open while you pick shots from it, so comparing shots does not mean re-opening the list after every click. It folds away when a shot is opened from elsewhere (Analytics, Dial-In, Orders, or a link inside the shot's own page) or with the collapse button in its header, so that shot gets the full width, and the arrow button at the left of the topbar opens it again; every other page uses the full width.

On narrow viewports (phones, portrait tablets) the topbar tabs are hidden and a **bottom navigation bar** takes over: Shots / Live / Library / Analytics by default, plus a "More" sheet collapsing Dial-In / Maintenance / Settings / Orders — every entry has an inline icon, no emoji anywhere in the nav chrome. The Shots tab opens the shot detail view directly — the last-selected shot (persisted in `localStorage`), falling back to the newest one. The shot list itself is reachable exclusively through the left **burger drawer**, which slides in as an overlay with a backdrop — open it by tapping the burger icon or swiping right from the left screen edge, close it by swiping left on the open drawer or tapping the backdrop — reachable from any view/mode alongside the bottom nav — so you can jump to the shot list without leaving Live, Library, or Analytics first, and tapping a shot there closes the drawer and opens its detail view. Buttons and controls that are hover-revealed on desktop (e.g. the shot-list compare button, the star rating) get a full 44×44px touch target on touch devices instead. Two things are not yet mirrored into the mobile layout: pending-count badges (Wartung/Bestellungen) don't show up on the "More" sheet entries, only the section's visibility is gated the same way as on desktop; and the Live tab's pulsing "shot in progress" indicator isn't mirrored onto the bottom-nav icon, which only shows or hides.

**Addresses and the Back button.** Every view and every shot has its own address, so you can bookmark it, share it or reload the page and land on the same view or shot. Back closes an open sheet or dialog first and only then returns to the previous view, instead of leaving the app. A comparison of two shots has its own address as well, so a reload or a shared link shows the same comparison, and Back from a comparison you started returns to the first shot.

**Configurable bottom-nav picks (mobile only).** Which 4 destinations show up as the main bottom-nav icons is configurable from Settings → Appearance → "Mobile bottom navigation": a checkbox to show/hide each destination plus up/down arrows to reorder them (no drag-and-drop). Shots is pinned as a mandatory, always-first slot. Once 4 destinations are checked, further checkboxes disable themselves rather than silently bumping an earlier pick out of the bar. Anything left unchecked automatically falls into the "More" overflow sheet. This sits on top of the existing capability gates — a destination hidden because the machine is offline (Live) or Orders isn't enabled (Bestellungen) still never appears in the bar even if selected. The choice is stored only in the browser (`localStorage`, not synced to the server); clearing site data or an empty/corrupted stored value falls back to exactly today's default set described above. Desktop's topbar is unaffected — this is mobile-only, by design.

View, filter and sort choices are saved in the app itself and shared between your devices, so they follow you to another browser or to the installed app.

**Settings page.** Settings is a grouped list like Home Assistant's settings: a verdict at the top (the active machine's connection state, its live machine icon and the number of machines), then rows for Appearance, Machines, Coffee, Notifications, Data, What's New, Developer and About. Each row opens a sub-page. On a phone the sub-page replaces the list and has a back arrow; on desktop the list stays on the left and the sub-page opens on the right. Adding or editing a machine, the live connection, shot logging defaults, bean freshness (under Coffee) and AI assistants open as a dialog on desktop and as a bottom sheet on phones; closing without saving keeps the stored values. The search in the top bar finds any setting by its label, and the ⋯ menu holds "Restart setup tour". What's New shows a small roast dot while a release is still unread. About shows the version and the open-source licenses: every bundled library, font and model and every Go module of the server, with its license and source link, plus the full license texts. Below them, the Help card links to the documentation (the wiki), the GLP community on Discord and GitHub's form to report a bug or suggest a feature; each link opens in a new tab.

**Notifications (Settings → Notifications).** Three of the app's automatic push notifications aren't Orders-specific — the machine finishing warming up, a bean's stock running low and a maintenance task becoming due — so their on/off toggles live under Settings → Notifications rather than inside the Orders admin panel, and work regardless of whether `enable_orders` is set. The other three notification types (shop opened/closed, new order to barista, order status to customer) stay under Orders → Kiosk link and notifications, since they can't fire without Orders enabled anyway. A switch takes effect at once, there is no save button. Both locations change the same stored settings. The card uses `GET/PUT /api/notify/settings`, which works whether or not `enable_orders` is set, so notifications set up while Orders was on can still be switched off after turning Orders off. Below the toggles the card shows the device these notifications go to; that device is chosen under Orders → Kiosk link and notifications → Barista notification, and without one nothing is sent. Due maintenance is checked once an hour between 8:00 and 22:00, and the message lists every task that is due. Machines switched off under Settings → Machines are left out. Each task is announced once until it is no longer due. Paused or switched-off tasks and tasks never marked done send nothing.

## Configuration options

| Option | Description | Default |
|---|---|---|
| `sync_interval` | Auto-sync interval in minutes (1–60) | `5` |
| `preheat_time` | Warmup time in minutes — how long after switch-on until the machine is ready to brew (1–120) | `20` |
| `enable_orders` | Enable the order management system — barista backend tab + customer order card support; disabled by default | `false` |
| `debug_logging` | Verbose diagnostic logging (e.g. every step of the bean import flow) in the app log — off by default so it never spams normal operation, switch on when actually diagnosing something | `false` |
| `expose_api_port` | Whether `GET /api/token` answers requests that don't arrive via HA Ingress (#803). Turning this off stops **direct-port browser access to the app** from working at all (this includes the installable PWA — it's just the installed form of that same UI), and breaks **first-time setup of the Order Card's direct-URL mode**, since none of those have any other way to obtain a token — an already-configured direct-URL Order Card keeps working. Does not unmap port 8099 itself, and does not narrow the trust boundary below the whole Supervisor app network. See [Trust model](#trust-model) above. | `true` |
| `allowed_hosts` | Extra host names the app answers for, separated by commas (#1430). Since 3.4.0 the app refuses requests for unknown host names; it always answers for IP addresses, `localhost`, its Home Assistant hostname and local network names such as `.local`, `.lan`, `.home.arpa` or `.fritz.box`. Add your own domain here when you reach the app through a reverse proxy, for example `glp.example.com`. | empty |
| `port` | Port the app server listens on (1024–65535) | `8099` |

**Machine host and switch entity are configured in-app, not here.** They used to be app options (`machine_host`/`switch_entity`); as of this release they've been removed from the app's Configuration page entirely — set them under **Settings → Machines** instead, for the default machine (#1) exactly the same way as any additional machine. An upgrading install's previously-configured values are carried over automatically; nothing to redo.

### Automatic restart (watchdog)

The app checks itself every 30 seconds by loading its own start page, which touches neither the database nor your machine. If the app stops answering three times in a row, it is marked as unhealthy. Home Assistant only restarts it then if **Watchdog** is turned on under **Settings → Apps → GLP → Info** (off by default). With Watchdog on, a hanging app is restarted within about two minutes, and an app that stopped unexpectedly is started again. A standalone Docker install only marks the container as unhealthy and does not restart it by itself.

## Standalone Docker Installation

GLP is published as a plain multi-arch Docker image
(`ghcr.io/mxkissnr/gaggiuino-local-profiler/{arch}`, `amd64`/`armv7`/`aarch64`), so
it runs on any Docker host, not just Home Assistant OS. This is the path for
Home Assistant installs that have no Supervisor and therefore no Home Assistant app store —
**HA Container**, **HA Core**, and any Docker-based NAS setup (Unraid, TrueNAS
SCALE, Synology, …) running its own separate HA Container instance.

> ℹ **armv7 (32-bit ARM) is supported** alongside amd64 and aarch64. The armv7 image is not regularly tested on real hardware.

```bash
docker run -d --name glp --restart unless-stopped \
  -p 8099:8099 -v ./data:/data \
  -e TZ=Europe/Berlin \
  ghcr.io/mxkissnr/gaggiuino-local-profiler/amd64:latest
```

Or use the ready-made
[`docker-compose.standalone.yml`](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/docker-compose.standalone.yml):

```bash
docker compose -f docker-compose.standalone.yml up -d
```

The `/data` volume is required — it holds the shot database, coffee library,
bean images and API token, and must survive container restarts/updates.

### Env vars that replace Supervisor-only config

Two things the HA Supervisor normally provides for free — the app's own
Configuration page and a Supervisor token for talking back to HA — don't exist
outside HA OS. GLP falls back to environment variables for both, all optional:

| Env var | Replaces | Notes |
|---|---|---|
| `MACHINE_URL` | — | Only a display fallback: `GET /api/status` reports it as the machine URL while the default machine has no host. It does not configure a machine; set the host in Settings → Machines |
| `TZ` | the time zone Home Assistant passes to the app | Your IANA time zone, e.g. `Europe/Berlin`; default `Etc/UTC`. Achievements, statistics weeks and bean age count days and hours in this zone; the log shows the zone in effect at startup (`local time zone: ...`) |
| `GLP_SYNC_INTERVAL` | `sync_interval` app option | Minutes (a positive whole number), default `5` |
| `GLP_PREHEAT_TIME` | `preheat_time` app option | Minutes (a positive whole number), default `20` |
| `GLP_ENABLE_ORDERS` | `enable_orders` app option | `true`/`false`, default `false` |
| `GLP_DEBUG_LOGGING` | `debug_logging` app option | `true`/`false`, default `false` |
| `GLP_EXPOSE_API_PORT` | `expose_api_port` app option | `false` turns it off; anything else (or unset) leaves it on, default `true` |
| `GLP_HA_URL` + `GLP_HA_TOKEN` | `SUPERVISOR_TOKEN` (HA API access) | Restores auto-sync, switch-entity power control and push notifications — see below. Both must be set together. |

`GLP_HA_TOKEN` is a normal Home Assistant **long-lived access token**: in HA,
open your profile → **Security** tab → **Long-lived access tokens** → **Create
Token**. `GLP_HA_URL` is your HA instance's base URL, e.g.
`http://homeassistant.local:8123`. This grants GLP the same HA API access the
Supervisor token would — treat it like any other credential (Docker secret,
`.env` file kept out of version control, etc.), not a hardcoded value in a
committed compose file.

If `options.json` exists (e.g. a bind-mount left over from an earlier
Supervisor install), it always wins over these env vars — see [Configuration
options](#configuration-options) above.

### What's different without a Supervisor

| Feature | HA OS / Supervisor app | Docker standalone |
|---|---|---|
| Ingress sidebar panel | ✅ native | ❌ — use a Lovelace iframe/Webpage card pointed at `http://<docker-host>:8099` instead (see [Embed in HA Dashboard](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/README.md#embed-in-ha-dashboard)) |
| Update notification | ✅ (Home Assistant app store) | ✅ — the app checks GitHub releases itself either way |
| HA auto-sync / switch-entity power control / push notifications | ✅ automatic | ✅ with `GLP_HA_URL` + `GLP_HA_TOKEN` |
| MQTT auto-discovery | ✅ | ❌ — enter the broker host/port/user/password manually under Settings → MQTT (already the fallback path on HA OS too when no MQTT service is registered) |
| App configuration (`sync_interval`, etc.) | ✅ App Configuration page | ✅ via env vars, see table above |
| Machine configuration (Settings → Machines) | ✅ | ✅ identical, unchanged |
| GLP Integration (Marketplace / HACS) — sensors, Order/Shot Card zero-config mode | ✅ auto-discovers the app | ✅ — enter the GLP URL manually on the integration's config step (auto-discovery needs a Supervisor) |
| Backup/restore (in-app export) | ✅ | ✅ identical, unchanged |

### The machine is not reachable

When **Test connection** under Settings → Machines fails, it names the reason. GLP connects from inside the container, so the machine can be unreachable for GLP although its page opens in your browser. Run the same test from inside the container, with the machine's IP address:

```bash
docker exec glp wget -t 1 -T 5 -O- http://<machine-ip>/api/system/status
```

A Gaggiuino answers with JSON. For a GaggiMate, request its web page instead: `http://<machine-ip>/`. If there is no answer, check:

- **Host name.** Names ending in `.local` usually do not resolve inside a container. Enter the machine's IP address.
- **Overlapping networks.** By default Docker picks its networks from `172.17.0.0`–`172.31.255.255` and `192.168.0.0/16`. If the subnet of a Docker network contains the machine's address, the request never leaves the Docker host. `docker network ls` lists the networks, `docker network inspect <network>` shows the subnet of one. To give GLP's own network another subnet, add this to the compose file, then run `docker compose down` and `docker compose up -d` with that file:

  ```yaml
  networks:
    default:
      ipam:
        config:
          - subnet: <unused-subnet> # a range that neither your home network nor Docker uses
  ```

  The default `bridge` network, which `docker run` uses, takes its subnet from `bip` in Docker's `daemon.json`; restart Docker afterwards.
- **Docker Desktop on macOS.** Without the Local Network permission, containers reach the internet but no device at home. Turn on **Docker** under System Settings → Privacy & Security → Local Network.

## Multi-machine (v2.0.0)

GLP can manage more than one espresso machine from a single app instance — no second app install needed. Each machine is either:

> The `type` you pick when adding a machine (Settings → Machines) selects the **firmware adapter** GLP talks to — it is not a physical-brand setting. There is no Gaggia-specific (or any other brand-specific) logic anywhere in GLP. Any single-boiler machine running a Gaggiuino or GaggiMate controller board — Gaggia Classic, Rancilio Silvia, Lelit, and others — works identically once you pick the matching `type`.

- **Gaggiuino** — the original REST + protobuf-WebSocket machine type this app was built for. Full support: shot sync, live status, profile create/read/update/delete, profile select.
- **GaggiMate** ([jniebuhr/gaggimate](https://github.com/jniebuhr/gaggimate)) — a different ESP32 controller with a JSON WebSocket API and binary shot-history files. Live status and shot history sync are supported and have been verified against real GaggiMate hardware; Standard and Pro (Extended) profiles can be created, edited, and deleted from GLP — saved straight to the machine over the same WebSocket connection, since GaggiMate keeps no local profile copy of its own; the preview chart mirrors GaggiMate's own profile visualization (continuous pressure/flow curves, solid where a phase actively controls that parameter and dashed where it's just a held value, named phase regions); GLP does not start brews; on a Gaggiuino machine a brew can only be started with its physical brew switch, and GLP merely detects it, it never sends a start command. **Water level:** GaggiMate firmware always reports `wl=100` when no ALBA sensor is installed, so the water level field is opt-in — enable "Water level sensor installed (ALBA)" in the machine's settings form once the sensor is present; the idle Live view then shows the current tank level. **Weight in shot chart:** when a scale was connected during a shot (a Bluetooth scale, or with newer firmware also a hardware scale) the curve is labelled "Weight"; when only a volumetric estimate was available it is labelled "Weight (estimated)" and drawn as a dashed line. **Phase markers and stop reason:** with firmware v1.9.0 or newer, newly synced shots carry the phase changes the machine recorded, so the shot chart marks each phase at the moment it actually started, and the duration card shows why the shot ended (target weight, pressure, flow or water volume reached, phase time elapsed, safety timeout, button released after a held phase, target ratio reached, or stopped manually). **Instant sync:** GaggiMate announces each saved shot, and GLP pulls it right away instead of waiting for the next scheduled sync. **Machine warnings:** the idle Live view lists the warnings the machine itself raises (e.g. water tank low, flush recommended, scale battery low) and a hint when the machine reports a firmware update. **Display state:** with firmware v1.9.0 or newer, the idle Live view's title shows what the display itself reports instead of "Machine ready" while it is starting, waiting for its controller, updating its firmware, running an autotune, has mismatched display and controller firmware, or reports a controller error (with its error code); the warm-up countdown is hidden meanwhile. An unreachable machine and standby are still shown first.
- **Other machine** — for a machine whose firmware sends its finished shots to GLP itself. GLP never connects to it: the form asks for no host and instead creates a token, shown once, which you enter in the firmware together with GLP's address (port 8099). Shots appear with curve, notes, bean, maintenance and statistics; the score needs a pressure series. There is no Live tab, no profiles and no machine control for it. A machine that already has shots cannot change to or from this type. The token can only submit shots for its one machine, but it travels unencrypted, so use it in your home network only. **Create new token** ends the old one at once. Developers find the format, the rules and an ESP32 example in the [open interface guide](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/docs/open-interface/README.md).

**Machine control (opt-in).** An opt-in feature for a GaggiMate on firmware v1.9.0 or newer. Turn on **Machine control** in Settings and a **Flush** button appears on the idle Live view while the default machine is a connected GaggiMate: it honours the machine's own flush duration, and **Stop flush** ends both a fixed-length flush and a hold flush (the machine caps a hold flush at 60 s). The button is hidden for a Gaggiuino machine. When the machine pauses a brew to raise warnings, GLP shows a confirmation dialog listing them with **Start anyway** and **Back**; the dialog closes as soon as another client or the machine itself answers, and expires after 60 s. On firmware v1.10.0 or newer, marking backflush or descaling done in GLP (on the Maintenance page or with the MCP tool `mark_maintenance_done`) also resets the machine's own counter for that task, so its backflush or descaling warning clears. GLP sends this once over the existing connection and never retries; if the machine is not connected or does not confirm, the task is still marked done in GLP and the machine's own warning stays visible on the Live tab. Machine control is off by default, and the setting is deliberately not part of backups.

| | Gaggiuino | GaggiMate |
|---|---|---|
| Shot sync | ✅ | ✅ |
| Live status (temp/pressure/flow) | ✅ | ✅ |
| Water level | ✅ | ✅ with ALBA sensor (opt-in flag in machine settings) |
| Profile read | ✅ | ✅ |
| Profile create/update/delete | ✅ | ✅ (Standard + Pro, saved straight to the machine) |
| Brew start from GLP | ❌ (machine has no start API either) | ❌ |
| Flush from GLP | ❌ | ✅ v1.9.0+, opt-in |
| Brew confirmation | ❌ | ✅ v1.9.0+, opt-in |
| Mode and scale tare via API | ✅ | ✅ v1.9.0+, opt-in |
| Machine settings via API | ✅ | ✅ v1.9.0+, selected settings, opt-in |
| Settings backup and restore | ✅ | ✅ v1.9.0+, restore opt-in |
| Installed firmware version, update and release channel | ✅ | ✅ update and channel v1.9.0+ |

On upgrade from a pre-2.0.0 install, the existing `machine_host`/`switch_entity` app options were automatically migrated into machine #1 (named "Gaggiuino", marked as the **default machine**) — no manual steps, and every existing URL, shot id, image and annotation keeps working exactly as before. (Those two app options have since been removed from the Configuration page entirely — see [Configuration options](#configuration-options) above.) Add further machines from the app's **Settings** view (name, type, host, optional HA switch entity); the form's "Test connection" button saves the machine first (if it hasn't been already) and then tests it, showing the result inline while the form stays open — this implicit save never starts a shot import on its own (see below), only an explicit "Save" click does (and only "Save" closes the form). The default machine keeps its original REST API surface untouched.

**Deleting a machine deletes its data.** Delete in the machine's ⋯ menu removes the machine together with its shots (trashed ones included, with notes and photos), maintenance tasks and log, cached profiles and orders. Its machine backups are kept and stay under "Backups of deleted machines". The confirmation names how many there are; download a backup under Settings → Data first if you want to keep them. Adding the machine again imports its shot history once. The default machine cannot be deleted: make another machine the default first. Data that a machine delete in an earlier version left behind is kept; the app log names how many rows per table at every start.

Any machine's row has a **"Set as default"** button, and every machine — including the current default — can now be **deleted**, both behind a confirmation. Deleting the current default while other machines still exist requires reassigning the default to another machine first (a deliberate two-step flow, not an automatic reassignment); deleting the very last remaining machine is always blocked, since at least one machine must exist at all times.

A machine switcher in the topbar (only shown once a second machine is registered) lets you pick "All machines" or one specific machine — Shots list and Analytics scope to that choice, and in "All machines" mode each shot in the list carries a small machine-name badge. **Shot sync now runs for every registered machine** (not just the default one) — since v2.2.0 the scheduled and manual sync loops poll every enabled machine's own adapter and ingest its shots, and explicitly saving any machine (not just the default one's host) immediately triggers a catch-up sync for it, instead of waiting for the next scheduled tick. When a machine's initial backfill has more than a handful of shots to fetch, a small progress indicator (e.g. "Import 12/40") appears on its own row under the sidebar's shot counter until it finishes, followed by a brief toast confirming the import is done. This progress updates live over a push connection (`GET /api/events`, Server-Sent Events) instead of only refreshing every 30 seconds — if that connection can't be established (e.g. an unusual network path), the app automatically falls back to the previous 30s polling behavior, so the indicator and toast keep working either way. **The Live tab follows the selected machine** — pick any machine in the topbar switcher and the Live tab shows that machine's own brews, steam, flush and descale sessions, its preheat countdown and the quick rating after its shot; with "All machines" it shows the default machine. GLP polls another machine only while a Live tab shows it or while that machine's own power switch is on, so a machine nobody looks at gets no extra requests.

Each machine can be given its own **colour theme**, so machines in a multi-machine setup are easy to tell apart at a glance. Pick one of 8 curated presets (Amber Americano, Ruby Ristretto, Copper Cortado, Twilight Turkish, Marbled Macchiato, Ember Espresso, Mulberry Mocha, Frosty Flat White) or a custom flat colour or two-stop gradient from the machine form's swatch picker. The theme colours a detailed machine icon — rectangular display for Gaggiuino, round puck for GaggiMate — shown in the machine list, the machine form's live preview, and the topbar machine switcher; a machine with no theme set keeps rendering in the app's own accent colour.

When the **active machine** (the one selected in the topbar switcher, defaulting to the default machine when nothing is explicitly selected) has a colour theme set, that theme also becomes the **whole app's accent colour** — Settings' "Color scheme" swatch picker is overridden live wherever it applies (buttons, highlights, active states), updating instantly as you switch the active machine or edit its theme, no reload needed. This is additive: the swatch picker keeps working exactly as before when the active machine has no theme, and its swatches stay clickable even while overridden (so your pick is still recorded for later, and used as the fallback accent) — just shown dimmed with a short note explaining why they currently have no visible effect.

### Gaggiuino settings/control API proxy

Phase 1 of making `glp-integration` a full replacement for the community [ALERTua/hass-gaggiuino](https://github.com/ALERTua/hass-gaggiuino) integration (see the [compatibility table](#alertuahass-gaggiuino-compatibility) below): a Gaggiuino machine's own settings and control surface, proxied through GLP's API so `glp-integration` HA entities can consume it without talking to the machine directly. The list below describes a Gaggiuino; what a GaggiMate supports is in its last entry. Firmware update-checking/triggering and the release-channel setting now also have a GLP web app UI (see below); opmode/tare/service-test/save-active-profile/live-state stay backend-only, exposed only through `glp-integration`.

- **Settings**: `GET /api/machine/settings?category=<boiler|system|display|scales|led|theme|versions>` (category omitted returns all) and `POST /api/machine/settings/<category>` proxy the machine's own `GET/POST /api/settings/*` — which already applies and persists to flash in one call. `POST /api/machine/settings/save` additionally persists whatever's currently applied in RAM to flash over the machine's WebSocket channel (`c_save_settings`) — mirroring the machine's own RAM-apply/flash-persist split, for parity with the community integration rather than something GLP's REST-based settings writes above need.
- **Control**: `POST /api/machine/opmode` (`{mode}` — `BREW_AUTO`/`FLUSH`/`DESCALE`/`STEAM`/`FLUSH_AUTO`/`HOT_WATER`/`HOME`), `POST /api/machine/tare` (requests a scale tare), `POST /api/machine/service-test` (`{peripheral}` — `PUMP`/`VALVE`/`VALVE_B`/`LED`, only takes effect while the machine is idle), and `POST /api/machine/profile/save` (persists the currently active profile + its ID to flash). `BREW_MANUAL` is deliberately not an accepted `opmode` value — live-verified against a real machine that entering it while idle is a silent no-op (no acknowledgement, mode unchanged), so GLP can't remote-start a shot this way and doesn't pretend to.
- **Firmware**: `GET /api/machine/firmware/progress` and `POST /api/machine/firmware/update` proxy the machine's own OTA update-and-poll flow. `GET /api/machine/firmware/version` (#620 Phase 1) additionally answers whether an update is even available before triggering one — the machine's own API has no such check (`GET /api/settings/versions` only reports the *installed* commit-hash version); this compares it against the latest matching release on the firmware's own GitHub project ([`Zer0-bit/gaggiuino`](https://github.com/Zer0-bit/gaggiuino), filtered by the machine's configured `system.releaseChannel`, cached for an hour to stay well under GitHub's unauthenticated rate limit), returning `{ installed, installedFrontend, latest, updateAvailable, partial, releaseUrl }`: `installed` is the controller firmware (`coreVersion`), `installedFrontend` the frontend firmware (`frontVersion`, null on firmware that does not report it), `updateAvailable` is true when either of them differs from the latest release, and `partial` is true when the two differ from each other, the trace of an update that did not finish. If the GitHub lookup fails (rate limit, network) the endpoint still returns `200` with `installed` set and `latest: null`, and serves the last known good `latest` while a transient failure lasts — a GitHub outage never hides the installed firmware version. While the machine is off, `installed` is null and `lastKnown` holds the version it reported last with the time of that reading (`{ installed, installedFrontend, partial, readAt }`); the row in the settings shows it in grey, and "Firmware version unknown" only if GLP never read one. Consumed by `glp-integration`'s machine firmware `update` entity, and (#1044, moved onto the machines list by #1046) by the GLP web app itself: every saved Gaggiuino machine's row in **Settings → Machines** shows a firmware status badge (installed version, or the latest available one when an update exists) without needing to open Edit — clicking the badge expands an update-available banner (styled after the app's own self-update banner, changelog link included) with a **Start update** button and a progress bar that names the firmware component currently being flashed (controller firmware, frontend firmware or frontend filesystem) while the OTA runs, polling `firmware/progress` until it finishes. Since a multi-component OTA flashes each component in turn with its own 0-100% cycle, the bar is only ever a per-component figure — the stage name is what tells you it has moved on rather than restarted. On firmware that migrates its partition layout after an update (Gaggiuino `main-8aaf6f0` and later, reported in the progress payload's optional `migration` object), the bar stays up through the migration and shows the machine's current step, the panel asks you to keep the machine powered on, and the minutes in which the machine restarts and cannot be reached count as part of the update rather than as a failure. **Start update** is hidden while an update runs. If an update stops halfway (controller and frontend on different versions), the row shows an **Update incomplete** warning naming both versions, and the update can be started again. When the machine reports a failed update without an error text, the message names the stage that failed (controller firmware, frontend firmware or frontend filesystem). A GaggiMate works the same way on firmware v1.9.0 and later, with these differences: the machine looks for releases itself and GLP shows what it reports over the live connection (the last known version without one), `partial` is always false, the stages are controller firmware and display firmware (`D_FW`), and the update is refused with `409` while the machine brews, flushes, steams or is already updating. GLP stores a settings backup before the update, as it does for a Gaggiuino. The release channel (Stable/Nightly) is in the machine's edit form while the machine is connected and is written with `PUT /api/machine/firmware/channel`. The machine's edit form separately gets a **release channel** selector (Stable/Test/Debug, `system.releaseChannel`) written back through the settings-proxy `system` category on save. For a Gaggiuino it only appears once the machine has already been saved at least once (a brand-new, not-yet-saved machine has no proxied settings to read yet).
- **Live sensor/system state**: `GET /api/machine/live` returns the latest cached `SensorStateSnapshotDto`/`SystemStateDto` pushed over a persistent WebSocket session GLP keeps open per machine (reused across every poll, respecting the firmware's 3-connection limit) — `null` for either field until the machine's first push arrives. The same cache feeds extra fields (`pumpFlow`, `weightFlow`, `waterTemperature`, `boilerState`/`valveState`/`steamValveState`/`valveBState`/`steamBoilerRelayState`, `thermocoupleFaulted`/`thermocoupleFaultReason`, `pressureSensorFaulted`/`pressureSensorFaultReason`) into the default machine's `GET /api/machine/status` once available. `valveState` is the main three-way brew solenoid at the group head, open during a shot and closed afterwards to vent line pressure. `valveBState` is a second solenoid present only on certain Gaggiuino hardware builds (dual-circuit / Mega / hot-water-tap mods), otherwise always closed.
- **GaggiMate**: Mode, tare and settings also work for a GaggiMate on firmware v1.9.0 and later. Everything that changes the machine needs **Machine control** switched on (`403` otherwise) and is refused with `409` while a process runs.
  - `POST /api/machine/opmode` accepts `STANDBY`, `BREW_AUTO`, `STEAM`, `HOT_WATER` and `GRIND`. The request succeeds only once the machine reports the new mode.
  - `POST /api/machine/tare` tares the scale.
  - `GET /api/machine/settings` returns all settings in one object. There are no categories; a request with `category` answers `501`. The Wi-Fi, access point and MQTT credentials are removed.
  - `POST /api/machine/settings` with `{"settings": {"targetSteamTemp": 140}}` changes the named settings and leaves the others alone. Writable are `startupMode`, `targetSteamTemp`, `targetWaterTemp`, `flushDuration`, `standbyTimeout`, `autowakeupEnabled`, `mainBrightness`, `standbyBrightness`, `standbyBrightnessTimeout`, `themeMode`, `clock24hFormat`, the `warn…` levels (0 off, 1 warning, 2 error) and the backflush and descaling intervals. Network, hardware and calibration values are not writable.
  - `GET /api/machine/live` reports the mode in `sysState.operationMode` (`sysState` is `null` while the machine is not connected) and the accepted modes in `operationModes`.
  - Service tests and saving the active profile answer `501`, the firmware has nothing comparable.

All of the above are documented in [`openapi.yaml`](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/go/internal/system/openapi.yaml)/`GET /api/openapi.json` (see [API spec](#api-spec)) and every `machineId`-scoped like the rest of the `/api/machine/*` surface.

### MQTT live-data transport (v2.27.0)

An alternative to the WebSocket connection above for getting live sensor/system data out of the machine: instead of GLP maintaining its own WebSocket session, it subscribes as an MQTT client to the topics the Gaggiuino's own built-in MQTT client publishes (`<prefix>/sensors`, `<prefix>/system`, plus `shot`/`profile/active`/`maintenance`/`notification`/`status`, all documented in the machine project's own [MQTT.md](https://github.com/gaggiuino/gaggiuino.github.io/blob/main/docs/rest-api/MQTT.md)). Deliberately **not** the machine's native Home Assistant MQTT Discovery — GLP stays the single data path and single HA device rather than splitting entities across two uncoordinated integrations.

- **Toggle**: Settings → Machines → "Live connection" → WebSocket (default) or MQTT. Switching to MQTT needs a broker host — either auto-discovered or entered manually (see below) — before it takes effect; with no host configured GLP silently stays on WebSocket even if MQTT is selected.
- **Broker auto-discovery**: with `services: [mqtt:want]` declared in `config.yaml`, the app asks the HA Supervisor's `/services/mqtt` endpoint for the broker Home Assistant's own MQTT integration is already configured against (e.g. the Mosquitto broker app) and pre-fills host/port/username/password in Settings. Installs with no MQTT service registered at all (or non-Supervised installs) fall back to manual entry — every field stays editable either way.
- **Encrypted connection (TLS)**: optional and off by default. GLP then verifies the broker's certificate, so the broker host must match a certificate from a public authority; self-signed certificates are refused. Remember the port, usually 8883. This covers GLP's own connection only: "Apply to machine" is not available with it, because the machine has no TLS setting.
- **One-click "Apply to machine"**: writes the same broker connection onto the Gaggiuino's own MQTT client settings (`mqttEnabled`/`mqttHost`/`mqttPort`/`mqttUsername`/`mqttPassword`/`mqttTopicPrefix`, via the settings proxy above), so the connection details don't need to be typed twice.
- **Same live-state cache, either transport**: `GET /api/machine/live` and the fields merged into `GET /api/machine/status` are byte-identical regardless of which transport produced them — `go/internal/machines` dispatches each cache read to either the WebSocket session or the MQTT subscription, both feeding the exact same field shape. `glp-integration` needs zero changes, since it only ever talks to GLP's own `/api/*` contract.
- **Primary sensor values actually use the push data (v2.27.2)**: `temperature`/`pressure`/`weight` — including in `GET /api/machine/status`, `glp-integration`'s sensors, and live shot recording — now come from whichever transport's cached snapshot is freshest, WS or MQTT, falling back to the REST poll only when neither transport has a fresh reading yet. `targetTemperature` stays sourced from the active profile/REST, since it's a configured setpoint rather than something either transport reports.
- **Scope**: MQTT only ever applies to the **default machine** (the classic single-machine case) — [multi-machine](#multi-machine-v200) installs' additional machines always stay on their own WebSocket session regardless of the toggle, since the broker/topic-prefix is scoped to one physical unit. Command writes (`opmode`/`tare`/manual-brew) and the machine's own native HA MQTT Discovery are both out of scope for this transport switch — commands stay on the existing WebSocket-based proxy above.
- **Firmware's own HA discovery**: recent Gaggiuino firmware has a built-in MQTT client (off by default). When enabled it publishes a Home Assistant device-discovery message (`homeassistant/device/gaggiuino_<mac>/config`) and creates its own HA device with boiler temperature, pressure, energy, target values and the active profile. Together with the GLP integration these readings then exist twice in Home Assistant. Both can run side by side; pick one source for dashboards and automations, or leave the firmware's MQTT off if GLP's entities are enough.

## Features

**Open pages stay in sync.** When something changes on another device — or in another tab — the affected view refreshes within seconds by itself, with no reload.

| Tab | Description |
|---|---|
| **Live** | Real-time pressure, flow, weight and temperature charts during a shot. On a Gaggiuino the temperature during a shot is the water temperature, as in the saved shot; the boiler itself can be hotter. When a brew starts, the most recent shot with the same profile name is automatically overlaid as a dashed reference curve. The reference chip next to the elapsed time opens a list of recent shots to pick another one, and **Clear** removes it; a phase bar above the chart follows the reference shot's phases. The tab is only visible when the machine is on (requires `switch_entity`). The **Set up shot** rows (bean, dose, grinder, grind setting, basket, puck screen, recipe) let you choose the next shot's setup before pulling it; the values are written onto the next finished brew's annotation automatically. When a shot ends, a quick rating strip appears under the curve: one tap on 1 to 5 stars and one on a taste tag (sour, bitter, balanced, thin) save the rating, a hint line says what the stars mean (1 undrinkable, 3 fine, 5 the best you can make), tapping the same star or tag again clears it, and **Later** hides the strip until the next shot. The shot list shows the same strip on the newest shot as long as it has no rating. |
| **Shots** | Shot history with full chart view, score (temperature and dose:yield ratio are scored against the shot's coffee bean's own brew-temperature/ratio recommendation from the Library, when set — otherwise a generic band, same as before), annotation (**coffee dropdown** from library, grinder, dose, notes, **drink type** (with a milk picked, the drink's milk amount is taken from that milk's stock on save and booked back if the drink or milk is later changed or cleared), **bean age at shot time** (the effective age when the shot used a frozen portion), when the selected bean has an active frozen portion a **frozen-portion pill row** to explicitly record which portion (or "not frozen") the dose came from — always offering "not frozen" alongside any active batches so that choice is deliberate too, resolved against the bag active at the shot's own timestamp, shown as a small ❄ badge in the shot list once picked, with the library's remaining count for that portion adjusted automatically on save (reversed if the choice is later changed), an optional **photo** of the shot shown as a small round thumbnail in the sidebar, a round **photo** at the start of the verdict, and a preview in the notes sheet, with upload/remove controls — picking a photo opens a zoom/pan crop editor so you control which part of the image becomes the thumbnail; clicking the hero photo or thumbnail opens it fullscreen in a lightbox) and a fullscreen chart. The shot page follows the Home Assistant page pattern. Its top bar shows the profile, the time, the machine and the bean's freshness, with a **compare** button (pick any other shot, or end a running comparison), a **Share** menu with the two card formats and a ⋯ menu with the downloads (.shot file, profile, all shots as CSV). The page opens with a **verdict**: the score as the big number, the dial-in advice as one sentence and the change against the compared shot (see below), with the shot photo at its start. Below it a row of figures (dose → yield, ratio + EY, duration + phases and why the shot stopped) and the chart, which is unchanged. **Notes & Rating**, **Coffee** and **Process** are grouped rows: the stars and the taste tag are set right on the page, **All notes** and the bean and grinder rows open every other note field in a sheet (a dialog on desktop) that saves on its own, and Process lists pressure, pump flow and temperature against their targets. **Similar shots** (the comparative grind advice with its thumbnails) fold away in one row. On desktop the chart sits on the left and the rows on the right; a phone shows one column. Viewing the newest shot of a bean additionally shows a **"Last grind"** baseline chip next to the grind advice, with the last recorded grind setting for that bean, so the baseline and any suggested correction read together. When an earlier shot exists with the **same profile on the same machine** and, if the shot names one bean, the **same bean**, the shot page auto-compares against it: the verdict shows the score change and names that shot, the Process rows show signed changes for pressure, flow and temperature, and the previous shot's pressure/flow/weight curves are overlaid on the chart as a dashed, lower-opacity **ghost curve** — all left out when there is no such shot. A shot without a bean, or with more than one, compares with the last shot of the same profile. This is separate from the manual comparison of any two shots, started with the compare button in the shot's top bar or on a row of the shot list. The manual comparison names the two shots A and B in its title, says in the verdict which one scored higher and by how much, and lists both side by side with the change from B to A: Recipe (bean, grinder, dose, yield, ratio, duration), Process (pressure, pump flow, temperature) and Result (score, rating, taste, extraction yield). The **sidebar shot list** shows a rich 3-line card per shot (plus its photo thumbnail when it has one): profile name + right-aligned score (and a machine badge in "all machines" mode) on line 1, coffee + dose on line 2, star rating + grinder + grind setting + time-of-day on line 3; the compare button appears on row hover/focus (always visible on touch). When sorted by "Newest", the full timestamp moves into a separator header above each group instead of appearing per row, using **hybrid date grouping**: recent shots (today/yesterday, up to roughly the last 14 days) keep their own per-day header with the number of shots that day, while older shots collapse into per-month headers (e.g. "July 2026") instead of accumulating one header per day forever — each month header is a **collapsible accordion toggle** (▸/▾ chevron), collapsed by default and expandable on click, with the expanded state kept for the rest of the session (not persisted across reloads). The coffee field is a dropdown populated from your bean library — custom entries not in the library are preserved. Annotation fields **auto-save** 1 s after the last keystroke, with an inline status ("Saving…" while pending, "Saved" with a check icon once saved) — the save is also flushed immediately on field blur, tab/page hide, or switching shots/modes, so a pending edit is never silently lost. When a known bean is selected, the bean's age at shot time is calculated automatically from the active bag's roast date and stored in the annotation, and **grinder/grind setting/dose are prefilled from that bean's own history** (its best-scoring historical grinder+grind combo, falling back to its saved known grind setting, falling back to its own last shot) rather than from whichever shot happens to be chronologically last — the same applies to the **↩ Clone last** button, so switching beans often no longer carries over the wrong bean's grind setting. Drink type options are loaded from the same menu used by the orders feature. The **Share** menu in the shot's top bar offers both card formats and exports the shot as a PNG card — two formats available: **Square (1:1)** 1080×1080 for feed posts, **Story (9:16)** 1080×1920 for Instagram Stories (in Story format the chart keeps a capped height and the extra room goes to the figures). Uses the native Web Share API on mobile, falls back to download on desktop. The card follows the shot page and your own active accent and theme (see [Accent color scheme](#accent-color-scheme)): GLP in the header with the shot number and date, **the bean name as the headline** (with a small origin-country stamp when the bean's origin is known; the profile name when the shot names no bean) with the profile and machine below it and the star rating, then the **verdict** as on the shot page (the score as the big number in the app's display face, the dial-in sentence or a phrase for the score, and the score change against the last comparable shot), the full-data chart with phase labels and legend, one row of figures (dose → yield, ratio, duration, average pressure, average temperature; a value the shot does not have is left out), and in the footer the app name with a short install code (e.g. `A7K2-M94X`), so a shared card can always be traced back to its install, next to a "Made with GLP" badge in your accent color. |
| **Analytics** | Aggregated statistics across all shots (section counters name the selected period, and the verdict names the machine or machines the numbers cover, following the topbar machine switcher): **Verdict** (one line for the last 30 days: shots and average score, last week against that average, your best bean), one sticky toolbar that filters the whole page by period, bean or profile, a **coffee year** (a day grid with streaks and perfect-shot days; tap a day for its shots, then step to the previous or next day with shots), a few **surprising facts** about your habits, your beans as a **shelf ranked by score**, **Personal Bests** (best shot linked directly, longest streak, favourite bean/profile, busiest day), **Score Trend** chart (30 / 90 / all), **Shot Calendar** heatmap, **Bean Stats** cards, **Profile Performance** bar chart, **Grinder Stats**, **Basket Stats** and **Puck Screen Stats** cards (shots, avg/best score, avg duration — grouped by `annotation.basketId`/`annotation.puckScreenId`, same as Grinder Stats), **Coffee World Map** (interactive: scroll/pinch to zoom, drag to pan — choropleth of bean origin countries flat-filled in the app's accent color (any coffee from that country lights it up — shot count/bean list stays in the hover tooltip, not the fill), initial view auto-framed on the countries/beans that actually have data instead of the whole globe, a blend's shots split proportionally across its origin countries, plus a pulsing point per bean at its geocoded growing region or a country fallback with an always-visible label (auto-hidden when it would overlap a neighboring label) once it has at least one shot, flag + localized country name tooltips, plus a home point ("Your cup") with a line from each origin country to it, and the distance to it in a country's details. The home country is set in ⚙ Settings → Appearance → Where your cup is, also reachable from the "Change location" link under the map: **Automatic** (the default) guesses it from the browser language, a chosen country is the same on every device and is part of backups, and **None** hides the home point, the lines and the distance), **Dose & Ratio Distribution** histograms, **Time of Day** bar chart coloured by avg score, a **Weekday × Hour heatmap** (a true 7×24 shot-count matrix, same visual language as the Shot Calendar), a sortable **Bean Ranking** table (shots, avg score, last grind setting used, and a last-5-vs-previous-5 scored trend indicator — click a column to sort), a **Machine Comparison** table (avg score, avg duration, temperature stability — mean absolute deviation from target — per machine, shown once a second machine is registered; deliberately ignores the active-machine filter since comparing machines only makes sense across all of them), and a per-bean **Dial-In Progression** chart (grind setting and score plotted across that bean's own shot sequence, with a bean picker). |
| **Library** | Coffee bean and grinder catalogue plus a **Recipes** tab. The library is one shelf (or a compact list), and tapping a bean opens its detail sheet with photo, stock, bags, and all actions. On a phone the sheet closes by swiping it down or tapping beside it, and for a bean imported from a shop the Reorder button opens that shop's page. Adding a bean uses that same sheet, with the photo on top and Save always in reach. A grinder, basket, puck screen or recipe opens its form on a tap in its list, and Delete sits in its ⋯ menu. Editing an existing bean, grinder, basket, puck screen or recipe has no Save button: each change is saved by itself, and the form shows whether it was saved or could not be saved. Bean cards show the **origin** as its own eyebrow line above the bean name (serif display font, regardless of accent theme — see [Accent color scheme](#accent-color-scheme)), flavor tags as quiet outline pills, and a small proportional **stock-remaining bar** next to the existing gram figure. Bean cards also show a **star rating** (average of that bean's shot ratings, purely computed — no manual field), a **best grinder+grind-setting combo** (e.g. "Best combo: Niche Zero @ 18 · Ø score 92" — computed across the bean's whole shot history, grouped by grinder and grind setting, shown once at least 3 shots share a combo so the average isn't a fluke), the **last grind setting you used** for that bean (e.g. "Last used: Niche Zero @ 18 · 2 days ago" — from the most recent annotated shot for that bean, so it's there from the very first shot rather than waiting for 3 like the best-combo line above it) and a **roast freshness badge** (days since roast, colored by degassing/peak/fading window, from the active bag's roast date — hidden once a stock-tracked bean's remaining stock hits zero). Beans support: **origin countries** (one or more, picked from a list of coffee-growing countries and shown as chips with flag and localized name — a bean with more than one origin is a blend, with an optional per-country weighting percent used to split its shots proportionally on the Analytics world map), **species** (Arabica / Robusta / Liberica / Blend — a constrained dropdown, manual-entry only), a **speciality/normal category** (a two-option dropdown, manual-entry only, defaults to normal — lets non-expert users group the order menu's bean list by everyday vs. unusual/high-end beans), **variety/cultivar** (Bourbon, Geisha, Typica, Caturra, SL28, … with suggestions — distinct from species, since e.g. Red Bourbon is a cultivar within Arabica), **processing** (Washed, Natural, Honey, Anaerobic, … with suggestions), **tasting notes as tags** (chips input; imports fill them automatically, notes stays free for personal remarks — see also the **flavor wheel** in the bean's detail sheet), **roast profile** (espresso / filter / omni, imported from shop tags), **growing region** (free text, geocoded server-side via Nominatim into map coordinates), a **product image** downloaded once from the shop on import (shown as a thumbnail and in the flavor wheel, clicking it opens it fullscreen in the same lightbox used for shot photos) — or uploaded manually if the automatic download fails (opens the same zoom/pan crop editor as shot photos). Any bean photo can be **cut out as a sticker** from the bean form: the bag is separated from the background on your own device (nothing is uploaded anywhere), with tap and brush touch-ups and pinch-to-zoom, and the transparent result replaces the photo and stands on the shelf without a background. The first cut-out downloads the cut-out models (about 60 MB) once from GitHub, so the app needs internet that one time; they are kept in the app's data folder and left out of backups. For installs without internet, the three files from the [glp-models release](https://github.com/mxkissnr/glp-models/releases) can be placed in the app data folder under `cutout-models/models-v1/`. Bean photos are cropped in the bag's 3:4 portrait shape, so tall bags are not clipped. Product photos with a plain or transparent background are cropped to the bag automatically before the cut-out. Optional **altitude, importer, harvest, price, producer and certification** fields (shown only when set; altitude/importer/harvest/price are imported where the shop provides them), a manual **brew recommendation** (temperature, ratio, time, note — shown only when set; no import source provides this as structured data), decaf flag, bag/batch tracking (roast date — entered via a native date picker, with a "today" shortcut — initial weight and an optional **batch/lot number** per bag, manual-entry only, consumption tracked per bag and total across all bags; a bean can hold several bags at once as a queue — the oldest open bag is the one currently in use, and its stock, roast date and batch number drive the bean card — the not-yet-opened bags can be drag-reordered to change which is used next, and emptied bags collapse behind a "Past bags" toggle), **frozen/single-dose portion tracking** (freeze one or more portions of a bag with a gram amount, a portion count and an optional past freeze date; a frozen portion ages at one twentieth of the normal rate while frozen (20 frozen days count as one day) and at the normal rate once thawed — thaw one portion at a time from a multi-portion batch rather than closing the whole batch out at once, or correct a portion's count/weight/freeze date after the fact if it was logged wrong; with several bags you choose which bag the portions come from, also afterwards, their age follows that bag's roast date, a shot from a portion counts on that bag's stock, and the portions stay on the bean card after the next bag is opened; the remaining stock includes the frozen portions until a shot uses them, so the shelf and the head of the detail sheet name how much is loose and how much is frozen, and the stock bar shows both parts of the total in two colours (the bag in use plus every bag you froze from; an untouched bag stays a "full" one); frozen badges show the freeze year plus the remaining/total portion count, plus a colored age badge for that portion's own effective age — separate from and never discounting the bag's own freshness badge; on the shelf a bean with frozen portions hangs icicles under its bag, longer the more is frozen), a manual **archive/restore toggle** (in the bean's detail sheet) to exclude a bean from the order card's bean picker without deleting it or touching its stock — independent of stock, an archived bean moves into the collapsed "Empty & archive" area of the shelf (where empty beans are tidied away too), carries an "Archived" badge there and stays editable and restorable, URL import from kaffeebraun.com, hoppenworth-ploch.de and elbgold.com (each individually toggleable) plus a generic fallback (Shopify/JSON-LD/webpage metadata) for any other shop, with a settings panel to add your own Shopify shop domains, barcode scan, QR code. Grinders support an optional **burr type** (with suggestions), **purchase date** (native date picker), a directly-uploaded **photo** (cropped via the same zoom/pan editor, clicking the thumbnail opens it fullscreen in the same lightbox used for shot and bean photos), and **burr wear tracking**: a "🔩 N shots · X g/kg since last burr swap" line (matched against annotated shots by grinder name, summing dose) with **Burrs replaced** in the grinder's ⋯ menu to reset the counter — separate from the calendar/shot-count-based cleaning maintenance system, since burrs dull with cumulative throughput rather than calendar time. Grinders also keep a **zero-point history**: entering the grinder's current zero point (e.g. after cleaning) logs a new value instead of editing past shots, and the grind-setting advice/comparisons built from shot history re-normalize each historical value to what it would read on the grinder today. A grinder that has never had a zero point set is unaffected. Recipes store brew method (Espresso, AeroPress, V60, French Press, Moka, Cold Brew), dose, yield, time, water temperature, water amount, ice amount, grind size, source URL and step-by-step workflow. Two further tabs, **Baskets** and **Puck Screens**, catalogue your basket and puck-screen inventory the same list-plus-edit/delete-plus-photo way grinders do: baskets carry a **wall type** (solid/precision/dual-wall) and **shape** (round/D-shape); puck screens carry a **thickness** — both as constrained dropdown fields. Either can be linked to a shot from the shot annotation panel next to the bean picker, the same ID-based linkage beans already use, and shows up alongside the bean/grinder chip on the shot's recipe card, in CSV export and in `.shot` label export. A **Profiles** tab manages the profiles on your Gaggiuino or GaggiMate machine — see [Machine profile editor](#machine-profile-editor) below. |
| **Dial-In** | The last 3, 5 or 10 shots of one bean, or of all beans: a verdict on whether the bean is dialled in, with the newest score, its trend and one score bar per shot; one row per shot with its grind setting (and whether it went up or down), dose → yield, ratio, time and average pressure (a shot without a weight is named by its date), where a click opens the shot's curve and a way to the shot; on desktop the pressure curves of these shots on top of each other, with time and pressure axes and a legend for the newest shot. Profile, bean and grinder are named once when all shots share them. The shot view's grind advice additionally flags brew ratios outside the classic espresso window (1:1.8–2.2) when the duration itself is fine. In a shot's annotation panel you can also pick how it tasted: **sour**, **bitter**, **balanced** or **thin**, one per shot, and tap it again to clear it. The tag only affects the grind advice and never the score. Sour points finer and bitter coarser. If the time is only slightly off and the taste points the other way, the advice says to keep the grind and check your puck prep; if the time is far off, the time decides. Balanced keeps the grind. Thin suggests a lower ratio or more dose instead of a grind change. When comparing shots of the same bean and grinder, shots tagged sour or bitter no longer count as the best setting. A **Guided Dial-In wizard** — see [below](#guided-dial-in-wizard) — walks through the whole set-grind → pull-shot → evaluate → next-grind loop step by step. |
| **Maintenance** | Opens with a one-line verdict: the task due next (with its machine and how far it is overdue), the number of due tasks and a done button, or a short all-good line when nothing is due. One sticky toolbar holds the machine filter (multi-machine setups only, local to this view and independent of the topbar switcher), **Add entry** and **Add custom task**. Below, the five built-in machine reminders (descaling, backflush, group head service, gaskets & screens, water filter), a per-grinder cleaning schedule and your own custom tasks appear as rows with a status label and a progress bar. Each grinder's schedule counts only the shots annotated with that grinder; with a single grinder in the library, every shot counts for it. Clicking a row opens its details (a popover next to it on desktop, a bottom sheet on phones): the interval (shots, days, both, or grams for grinders) and its thresholds, rename (custom tasks), **mark as done**, pause or resume, disable or delete, and that task's own history. Backflush and descaling also offer a **Guide**, a step-by-step checklist that unlocks the done button once every step is ticked. Disabled tasks fold away at the bottom and keep their history. A **paused** task is never due: its day count stands still until you resume it, shots and grams keep counting, and marking it done resets its counters without ending the pause. In multi-machine setups, descaling, backflush, group head and gaskets are tracked **per machine**; water filter and grinder cleaning stay **global** ("shared" tag, shown once). The **Maintenance Log** lists the newest entries (date, task, machine, shot count at the time without trashed shots, marked "all machines" for the shared water filter and grinder tasks, notes), with older ones folded away. Marking a task done adds an entry, past events can be back-filled with **Add entry** (task, date, notes), and each entry can be deleted. On desktop the tasks and the log sit side by side. Stored in `/data/maintenance_log.json`. On Gaggiuino firmware build 7889b7d+, **descaling and backflush also auto-sync from the machine's own native Service Log**: if the machine reports a newer descale/backflush event than GLP last saw, the task is marked done automatically (backdated to the machine's real timestamp) and tagged **"Auto"** on the row — older firmware is unaffected; every other task (group head, gaskets, water filter, grinder cleaning) and every GaggiMate stays manual. |
| **Achievements** | The stamp-card view — see [Achievements (stamp card)](#achievements-stamp-card) below. |
| **Orders** | Barista order management backend *(requires `enable_orders: true`)*. The page opens with how many orders are waiting and about how long the queue will take, and below it whether the machine is on and how much milk is left; the **Accept orders** switch sits in the top bar. A waiting order is accepted with one button that carries the suggested time (tap the time to pick another one) or declined with a reason; an order in progress is finished with **Done**. **History**, **Menu and milk**, **Guests** and **Kiosk link and notifications** each open in their own sheet (a dialog on desktop). **Menu and milk** manages the drink menu (emoji + name + optional **variants** — either manually entered strings, automatically sourced from the active bean library via the 🫘 toggle, or from the active milk library via the 🥛 toggle, persisted in `/data/menu.json`), an optional milk amount per order (**ml**) that is deducted from the matching milk in the library on order completion and noted on the order's shot, so entering the drink there later does not deduct it twice — milks with no stock left drop out of the active list, and lists the milk stock. **Guests** shows total orders and a per-customer breakdown; **History** lists finished and declined orders with today's count and can be cleared. **Push notifications** (under **Kiosk link and notifications**): four independent sub-sections — (1) **Notification types**: one on/off toggle per Orders-specific automatic notification (shop opened/closed broadcast, new order to barista, order status to customer) — preheat-ready and low-stock bean warning toggles moved to a "Notifications" card on the main Settings page since they fire regardless of Orders being enabled; all default to on, so an existing install's notification behavior is unchanged until a toggle is explicitly turned off; (2) **Broadcast recipients**: select one or more `notify.mobile_app_*` devices that receive a broadcast when orders open ("☕ open — order via the Kaffeebar menu"; preheat-aware: "opens in ~X min" while warming up) or close ("🚫 closed"); (3) **Barista notification**: one device that is notified instantly when any new order is placed (title: drink name, body: customer + note), when the machine finishes warming up ("☕ Machine ready — Warm-up complete — ready to brew"), and once per bag when a bean's remaining stock drops below the low-stock threshold ("🫘 Bean running low"; 100 g by default, see [Bean freshness](#bean-freshness)); (4) **Per-customer mapping**: assign a specific device to each HA user (all `person.*` entities are listed, plus anyone who has already placed an order) — that device is notified when their individual order is accepted, completed, or declined. Requires `homeassistant_api: true` and the HA Companion app. Customer-facing order placement is handled by the [GLP Order Card](https://github.com/mxkissnr/glp-integration/blob/main/DOCS.md#order-card); a tablet that stays on a table can also order through the [kiosk page](#kiosk-mode). |

### Shots without a date

A machine whose clock was never set stamps its shots with a time near 1 January 1970. GLP keeps such a shot exactly as the machine sent it, but treats any shot dated before 2020 as "Date unknown": the shot list shows it under its own "Date unknown" header after all dated shots, the shot page shows a "Date unknown" badge instead of a date, and Statistics, Dial-In and achievements leave it out. A maintenance task counts it only while the task has no last date yet, because GLP cannot tell whether the shot came before or after a service. Set the machine's clock so new shots get a real date.

### Sync paused: new shots do not arrive

GLP imports a machine's new shots only after it has matched the machine's shot numbers to the shots it already holds. If the machine can no longer serve any of those shots, for example after its SD card was replaced or wiped or after its shot counter was reset, GLP cannot tell whether the numbers still mean the same shots and imports nothing rather than risk filing shots under the wrong number. After a few syncs in a row without an answer, **Settings → Machines** shows **Sync paused** at that machine with the button **Import new shots**. It gives the machine's shots new GLP numbers after your existing shots, which stay as they are, and starts a sync. It cannot be undone.

### Bean freshness and photos

**Settings → Bean freshness** sets the roast-age bands behind the freshness badge on bean cards (degassing, peak, fading) and the number of grams left in a bag that counts as running low. The badge tooltip shows your own windows; **Reset to defaults** restores the built-in ones. A bean's **roast level** picks a matching window (each level is edited on its own in the card), and a bean can override its peak band with an optional **best for use** from/until range.

Every photo field has two buttons: **Choose photo** opens the gallery, **Take photo** opens a camera inside the app (it needs an HTTPS connection to Home Assistant, like the barcode scanner). Tap the preview to focus; the photo is cropped to exactly what the preview showed, then goes through the crop editor.

Once a grinder, basket, puck screen, bean or shot has a photo, its photo field also shows **Crop photo**. Every photo you choose or take is saved together with its uncropped original, so Crop photo reopens the crop editor on that original at the crop you picked last time, and you can widen the cut again as well as tighten it. For a bean cut out as a sticker, Crop photo opens the crop first and then the sticker editor, so the sticker is cut out again from the new crop; a sticker cut out from a photo without an original (for example by an older version of the app) has no Crop photo button. A photo saved without an original (by an older version of the app) opens as it is, with a short note that it can only be cut tighter, and is kept as the original from then on. Choosing or taking a new photo replaces the original too, and removing a shot photo removes its original.

### Empty beans

When a bean with tracked stock reaches 0 g and nothing of it is left in the freezer, GLP offers once, in a short message, to archive it. GLP never archives a bean on its own. Archiving takes the bean out of the bean pickers, the Order Card and the default MCP bean list. Its shots, statistics and achievements stay as they are, and **Restore** in its detail sheet (under **Empty & archive** in the Library) brings it back. Adding a new bag with stock brings an archived bean back automatically, however it was archived; if you archive it again, it stays archived until the next new bag. If you let the message pass, it does not return for that bag; it comes up again only after you add a new bag and finish that one. Beans without stock tracking are never offered, and beans that were already empty before this feature arrived are left alone, so you can archive those yourself in their detail sheet.

### Mixing beans in one shot

A shot can use more than one bean. In the shot's annotation sheet you add up to four beans and set the grams each one contributed to the dose; the app then deducts every bag by its own share instead of taking the whole dose from a single bag. The bean with the most grams counts as the shot's bean — it is the one named in the shot header and used for the score target. Because a mixed shot is deliberately not a single-bean reference, it is left out of the per-bean rating and of the grind suggestions built from a bean's own history; overall shot counts, kilos and scores still include it.

### Proven profiles for a bean

A bean's detail sheet lists, just below the best-combo and last-used grind lines, the brew profiles that have worked for it. A profile counts as proven once at least 3 rated shots of that bean ran on it on that machine and averaged at least 4 stars; each row shows that average and the number of rated shots behind it. Rows are ordered by your own star rating first and by the number of shots second — the shot score itself is left out, because it barely separates a good cup from a bad one. The pin button marks a profile as proven for this bean even with only a few shots, and pins are kept per machine. Pinning a profile, or taking one of the suggestions, only writes a note on the bean and never sends anything to the machine.

A bean without proven or pinned profiles instead gets up to three suggestions from similar beans. Two beans count as similar when they share the decaf setting and, if both carry a roast level, their levels are at most one step apart (when a level is missing on either side, the espresso/filter/omni roast type is compared instead, and omni fits all); a process has to match when both beans have one. Missing information never rules a bean out. A suggestion needs at least 3 rated shots averaging 4 stars across those beans, or a pin on one of them; with thinner evidence the section stays empty. Everything follows the machine selected at the top, and with "all machines" each row names its machine. Because profiles are matched by name, renaming a profile on the machine leaves its old entries marked "Not on this machine any more", and those can still be unpinned.

### Comparing two beans

**Compare** in a bean's ⋯ menu puts that bean next to a second one you pick from the library (the entry appears once the library holds two beans). The comparison opens inside the library: Back returns to the first bean's sheet, the button in the top bar swaps the two sides, and tapping the right bean's photo picks a different bean. At the top it says which bean works better for you and why (for example the same grinder and fewer shots until a good one), with the difference in average score as the big number; while either bean has fewer than 3 scored shots it says so instead of naming a winner. Below, rows compare the two beans: **Results** (average score, best shot, rating, number of shots, most common taste tag), **Dial-in** on the grinder both beans were used with most (best grind setting, average dose and yield, typical shot time, shots until the first one scoring 80 or more), **Aromas** (both flavor wheels, with the aromas they share highlighted and counted) and **Bean** (origin, roast age of the current bag, price per shot from the bag's price per gram and the average dose, grams left). A small dot marks the better value in rows where one value is better. Shots with more than one bean are left out, as in the other per-bean figures.

### Machine profile editor

> **⚠ Experimental / work in progress:** the bean-based profile suggestion (the Create profile button on a bean) is usable but not finished — it's a starting point derived from one fixed 4-phase skeleton, not a guarantee of a good shot for every bean. Always review the generated phases (and the live preview chart) before sending a suggested profile to the machine.

The **Profiles** tab in the Coffee Library lists the brew profiles currently stored on the machine (read via `GET /api/machine/profiles`); a tap on a profile opens it in the editor, and its ⋯ menu offers dial-in (Gaggiuino only), duplicate and delete. "+ New profile" opens the profile editor blank; a **Create profile** button (Gaggiuino only) on each bean card opens it pre-filled with a suggestion derived from that bean; **Duplicate** in a profile's ⋯ menu opens the editor pre-filled with that profile's own values — id cleared, name suffixed " (Copy)" — so "Send to machine" creates a new profile instead of overwriting the original. Works the same way for both Gaggiuino and GaggiMate profiles.

The editor covers a profile's name, water temperature, recipe (dose/yield/ratio) and its phases — each phase has a name, type (Flow/Pressure/Manual), a target transition (start/end/curve/duration/volume), a flow/pressure restriction, an optional per-phase water temperature override, stop conditions (time, pressure above/below, flow above/below, weight, water pumped) and a skip toggle. Phases can be added, removed and reordered; a live preview chart redraws as you edit, synthesizing a time series from the phase curves the same way the machine itself would run them.


Both editors, Gaggiuino and GaggiMate, share one layout. The preview chart comes first, and below it a phase timeline: one chip per phase, as wide as that phase's share of the total time, with its name and length. Tapping a chip shows only that phase's fields; its stop conditions are folded away until you open them, and the GaggiMate ramp settings appear only on a Pro profile. **+** at the end of the timeline adds a phase, **Remove phase** under the fields removes the one shown. The profile's own values sit in grouped rows below (on a Gaggiuino name, water temperature, dose, yield, ratio and stop weight; on a GaggiMate name, temperature, type, favorite, utility profile and description). The header has the close button on the left and one main action on the right, **Save to machine**; closing is the cancel. On a desktop the editor is a two-column dialog (chart, timeline and values left, the selected phase right); on a phone it is a full-height sheet.

**Bean-based suggestions** reuse a fixed 4-phase skeleton (adaptive preinfusion → bloom rest → linear pressure ramp → declining-flow finish) rather than inventing a different structure per bean — only the parameters vary: decaf and natural-process beans (more porous, easier to channel) get a longer, gentler preinfusion, a lower ramp pressure and a lower brew temperature; washed beans get a shorter preinfusion and standard espresso pressure. The recipe's dose/yield/ratio come from the bean's manual brew ratio if one is set, otherwise a default 18 g → 36 g (1:2) recipe is used. When the editor was opened from a bean, the suggestion can also be applied from inside it with the "Apply bean suggestion" button.

"Send to machine" asks for confirmation, then creates or updates the profile directly on the machine — on a Gaggiuino, new profiles are created over REST on firmware that supports it (falling back to the WebSocket API on older firmware), while updates and deletes always go over the WebSocket API (the machine has no REST endpoint for either); a GaggiMate is always written over its WebSocket connection — a failed send surfaces an error toast rather than failing silently. Profiles are saved locally first, so creating, editing or deleting one works even while the machine is unreachable, and the change is pushed to the machine automatically once it is reachable again.

### Target time per profile

Profiles built to run longer or shorter than a classic espresso (adaptive, blooming, lever, turbo) can get their own **target time**: in the Coffee Library's **Profiles** tab, open a profile's ⋯ menu, choose **Target time** and enter a window in whole seconds (5 to 300). The window belongs to that profile name on the active machine: the same name on another machine keeps its own setting, and matching ignores upper/lower case and surrounding spaces. The profile row shows the window.

With a window set, three things measure a shot's time against it instead of the classic 25–35 s: the time part of the shot score (full marks inside the window, then the same steps as before, measured from its edges), the grind advice on the shot page, and the target band of the Guided Dial-In wizard. Setting, changing or removing a window rescores that profile's earlier shots too. The shot page shows the window next to the duration, for example 45 s / 40–48 s. Without a window nothing changes.

The time part also keeps the score in step with the grind advice: a shot outside the window's near edges (2 s short or 7 s long) scores at most 74, and a shot beyond its far edges (7 s short or 15 s long) at most 59; without a window the edges are 23 s and 42 s, the far edges 18 s and 50 s. So a shot the advice sends to a finer or coarser grind never shows a green score. A GaggiMate shot that ended because its last phase's time ran out is judged without its time: the duration is left out of the score, and the advice goes by channeling, ratio and taste instead. A shot under 8 s counts as aborted: it gets no score, the shot list marks it, and Statistics and Dial-In leave it out.

**Aborted shots.** A shot shorter than 8 seconds counts as aborted: it gets no score and is left out of the statistics. Statistics you saw before updating can shift slightly because of this.

Utility profiles (flush, backflush) have no target time, and a renamed profile starts without one. The window is stored in GLP and included in backups; it is never sent to the machine. A bean's brew time and a recipe's target time stay informational and do not change the score.

### Picking beans and grinders

The shot annotation panel, the pre-shot setup and the guided dial-in pick the grinder from a dropdown of your library, and the guided dial-in and the recipe form pick the bean the same way, so a mistyped name can no longer start a separate grinder history. The grinder dropdown ends with **Other…** for a grinder that is not in your library. A name already saved stays visible and is kept when you edit it. With no grinders in your library the field is a plain text box, and so is the guided dial-in's bean field with no beans.

### Grind scales

A grinder under Library → Grinders can have an optional **Grind scale**: **Stepped** for whole clicks or **Stepless** for a dial, each with a range and a step. On a stepped grinder the grind setting is a dropdown of its valid values. On a stepless grinder you type a number inside the range; a comma is accepted and the value is saved with a dot. A grinder without a scale keeps the free-text field, which also fits formats like `1.2.3`.

A **Dial** scale fits grinders that read in parts: a number with ticks (`8.3`, in between `8.2,5`), rotation.number.click (`1.2.3`) or a number with a letter (`12E`). Set the first number, the ticks per number (written as digits or letters), optional clicks per tick as a third part, and whether half or quarter steps in between are allowed; **Common layout** fills these fields for the usual layouts and keeps showing the chosen layout until you change a field, every field stays editable, and an example line below the fields shows how settings will be written (`0.0 · 0.1 · 0.0,5`). Each part counts up to its last step and then moves the next part on (`8.5` is followed by `9.0` with six ticks, `1.9.9` by `2.0.0`, `12I` by `13A`). Advice, best combinations and guided dial-in count in the dial's smallest step, so `8.3,5` sits between `8.3` and `8.4`. A reading the dial cannot have, such as `8.7` with six ticks, is not accepted; `8.25` on a dial with half ticks is saved as `8.2,5`.

Enter the range you actually use rather than the grinder's full mechanical range: the guided dial-in and the comparative grind advice size their steps from it, and never suggest a value outside it or between two valid steps. The comparative advice reports its best setting on the grinder's own step.

Adding a scale never changes a saved setting, and 8 and 8.0 count as the same setting; values the app fills in or saves are written with every step of the scale, so 8.0 keeps its .0. A saved value that is not on a stepped grinder's list stays at the top of the dropdown, marked as not on this scale, until you choose another one. A setting pre-filled from earlier shots moves to the nearest valid value, and stays empty if it is outside the range. The scale is part of a backup.

### Guided Dial-In wizard

> **⚠ Experimental / work in progress:** the guided dial-in wizard is usable but still evolving — its grind suggestions are a starting point based on a target extraction-time band, not a guaranteed dial-in. Treat suggested grind steps as a helpful nudge, not gospel, and always confirm shots make sense before accepting a round.

The Dial-In page's **Start guided dial-in** button (or the **🎯** button on any bean card in the Library) opens a step-by-step wizard for dialing in a new bean or grinder, instead of pulling shots and comparing them manually. The Gaggiuino machine has no way to control grind — the wizard only ever tells you what to set on your grinder, it never automates anything.

Setup pre-fills a starting grind from, in order: the bean's best historical grind setting on the chosen grinder, the bean's saved **known grind setting** for the chosen grinder, the most recent shot ground on that grinder, or blank, plus the dose of the bean's last shot; both are fetched again when you change the bean or grinder in that step, but a value you typed is never replaced. Bean and dose are required. While a session is running, the button on the Dial-In page reads **Continue guided dial-in** and brings you back to it. Each round then shows the current grind setting large, with the yield your dose and target ratio aim for, and waits for a shot — new shots are never auto-matched to the session (you might pull one for a guest mid-session): when one appears, it's offered as a candidate with explicit **"This is my dial-in shot"** / **"Not this one, still waiting"** buttons. With a **default grinder** set, only the chosen grinder's numbers count: the bean's history and known setting on it, else that grinder's most recent shot of any bean.

Once a shot is confirmed, it's scored and the wizard suggests the next grind setting using a target extraction-time band of 25–32 s (aiming for the middle, 28.5 s): a time the shot page calls fitting (23–42 s, or 2 s below to 7 s above the profile's window) counts as "in the zone", and the step size behaves like a binary search — it starts proportional to how far off the first shot was and halves every time the suggested direction flips (overshoot), down to a 0.3 floor below which further refinement is noise for most grinders. When the profile of the first confirmed shot has a [target time](#target-time-per-profile), the wizard uses that window and its middle instead, for the whole session. The session is considered dialed in once two shots in a row land in that zone, or two shots in a row score 80+ within 0.5 grind units of each other; after 6 rounds without either, the wizard says so instead of looping forever. Each round can be accepted, overridden with a custom grind value, or the session can be ended early — a compact chip strip along the bottom always shows the round history (grind → score).

At the end (converged or manually stopped), the best-scoring round can be saved as the bean's **known grind setting** for that grinder, feeding back into the starting-grind suggestion the next time the same bean/grinder combo is dialed in.

### Profile Dial-In wizard

**Start dial-in** in the ⋯ menu of a Gaggiuino profile in the Profiles tab's list (GaggiMate profiles are not supported yet) opens a sibling wizard to the Guided Dial-In above — same session/candidate-confirm architecture, but tunes a machine profile's phases instead of a grind setting, for when a freshly created or bean-suggested profile isn't quite right yet.

Each round: confirm the trial shot (never auto-matched, same reasoning as the grind wizard — you might pull one for a guest mid-session), see its score, and pick how it tasted (balanced / sour / bitter / watery / channeling). The pick maps to exactly one concrete phase adjustment: sour/underdeveloped lengthens the Preinfusion phase or raises the Ramp phase's target pressure; bitter/over-extracted lowers the water temperature, the Ramp pressure, or shortens the Decline phase; watery/thin lowers the target ratio or raises the Decline phase's flow restriction; channeling lengthens or raises the Preinfusion phase's saturation threshold (distribution/tamping still matters — a profile change alone can't fully fix channeling). The step size behaves like a binary search on that one field, same philosophy as the grind wizard: it halves whenever the suggested direction reverses. Accepting a round sends the updated profile straight back to the machine before the next round starts waiting — there's no separate save step, the machine always reflects the session's current profile. The session converges on two consecutive "balanced" picks, two consecutive scores of 80+, or a 6-round safety valve.

This first version deliberately doesn't parse the phase data embedded on a shot record as a tuning signal — that field's exact shape hasn't been confirmed against real hardware — so the suggestion logic relies only on the shot's overall score and your own taste judgment, not an automated curve comparison.

### Guided setup wizard (v2.32.0)

A first-time install with **zero machines configured** opens a guided 3-step modal automatically, instead of landing directly on the empty Shots view: a **welcome** step explaining what GLP does ("Get started" / "Restore backup" / "Later"; "Restore backup" opens the same restore dialog as Settings → Data, for moving to a new install), a **connect your first machine** step that reuses the exact same add-machine form and test-connect logic as Settings → Machines (not a separate copy), and a **done** step pointing to Settings → Machines for adding more machines later.

Clicking "Later" — or closing the wizard at any point before the done step — does **not** mark it complete, so it reopens automatically on the next launch until either a machine gets successfully added or the wizard is seen through to the end. The connect step also offers an **"I don't have a machine yet, show me demo data"** link that seeds the same demo dataset described below and skips straight to the done step. **"Restart setup tour"** in the Settings page's ⋯ menu reopens the wizard on demand at any time, without affecting the completion state.

This is separate from the "machine unreachable" banner and first-run panel below, which cover a different situation: a machine that *is* configured but currently can't be reached.

### First-run onboarding & demo mode

If the Gaggiuino controller can't be reached (wrong/unreachable host, set under Settings → Machines), GLP shows a dismissible banner at the top of the page naming the configured host, with a link to the [wiki](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki) for setup help. Dismissal is per browser session.

When the database has no shots yet **and** the machine has never been reachable, the Shots view shows a **first-run onboarding panel** instead of the plain empty state: two setup steps (set the machine host under Settings → Machines, ensure the Gaggiuino is on the network) plus a **"Load demo data"** button.

Loading demo data seeds a static sample dataset — about a dozen shots with plausible pressure/flow/temperature curves and ratings, three sample beans (including a blend using the multi-origin `origins[]` field), and one recipe — so the Shots, Analytics (world map, score trend, bean stats), and flavor wheel views are populated for evaluation. While demo data is present, a **"Demo mode"** badge with an **"End demo"** button is shown in the sidebar; ending demo mode deletes exactly the seeded rows. Demo data can only be loaded into an otherwise empty database (no existing shots/beans/recipes).

### Live tab, switch entity and preheat timer

When `switch_entity` is set, the **Live** tab is hidden while the machine is off and appears automatically once it powers on. If no switch entity is configured the tab is always visible. The power toggle itself sits in the topbar next to the machine name.

Once the machine turns on, a preheat progress bar and countdown are shown in the Live tab. The machine is considered ready when **thermal stability** is detected: temperature must remain within ±1.5 °C over the last 30 seconds while at or near the target temperature. The fixed `preheat_time` timer acts as a safety ceiling — the machine will always be marked ready after that many minutes even if stability was not detected. **Gaggiuino with its own warm-up time:** on firmware that reports the machine's own warm-up state (main-12fe499 and newer) the countdown is the machine's own warm-up time (set on the machine), counted from its real power-on, so it matches the machine display, also covers a power-on outside Home Assistant and survives an app restart. The machine is ready when that countdown ends, as on the machine display; a stable boiler does not end it early. `preheat_time` and thermal stability then only apply while the machine stops reporting it. The timer does **not** reset on brief power cycles (off for < 5 minutes, still above 80 °C). The preheat state is exposed as HA sensors via the companion integration (`binary_sensor.…preheat_ready`, `sensor.…preheat_elapsed`, `sensor.…preheat_remaining`).

**"Ready by" scheduling (backend, v2.20.0+):** `POST /api/preheat/ready-by` lets a caller set a target wall-clock time by which the machine should be thermally ready; the existing 30s preheat watcher works backward from `preheat_time` (or from the machine's own warm-up time, which GLP reads from such a Gaggiuino and remembers) and turns `switch_entity` on automatically once the planned switch-on time is reached, then clears the target (one-shot). ⚠ This is a backend capability only — there is currently no UI in this app, the HA integration, or the Lovelace card to set a target. It becomes usable once the companion HA-integration service and Lovelace-card control ship in a later release.

On a machine running BREW_AUTO, the shot timer ends the instant the firmware itself reports the brew as finished, rather than waiting for the physical brew switch to be flipped back down (which BREW_AUTO leaves up after an auto-stop).

While idle (no shot, steam or flush running), the Live tab opens with the machine's state and its current temperature as the big number (the target below it), with pressure and water level underneath and the machine's warnings as rows. A warmed-up Gaggiuino on firmware that reports its own warm-up state (main-12fe499 and newer) shows **Reheating …** there while the boiler heats back up after a flush, and **Temperature not stable** while it is still more than 10 °C above the target, for example after steaming. This changes the display only: the machine still counts as warmed up, so no new countdown starts, no second ready notification is sent and the Home Assistant preheat sensors stay as they are. While a shot runs, the elapsed time is the big number next to the profile and its current phase, and pressure, flow, weight and temperature follow as one row, each marked in its chart colour; on desktop the chart sits on the left and the readings and the next shot's setup on the right. Steam and flush mode are shown as their own live states (badge, timer, running temperature/pressure), the same treatment brewing already gets, with the animated machine icon reflecting whichever mode is active. If a network-level fetch failure occurs (e.g. the machine loses power or drops off the network), the Live tab clears its stale readings instead of continuing to display the last values it had. With **machine control** turned on, a **Flush** button and the machine's brew-confirmation dialog also appear here — see **Machine control (opt-in)** above.

**Pre-shot setup.** In the Live tab, the "Set up shot" rows show the next shot's setup — bean, grinder and grind setting, dose, basket, puck screen and recipe — and a tap opens the fields to change it before you pull the shot. The selection is kept per machine (`localStorage`) so it carries across consecutive shots; "Reset" clears it. Fields you leave alone show your [shot logging defaults](#shot-logging-defaults). Choosing another bean fills in the grinder, grind setting and dose GLP suggests for it; without a suggestion the grind setting is empty, never the previous bean's. Once a shot finishes syncing, GLP writes the chosen values, and the defaults for the fields you left alone, onto its annotation automatically; a field you cleared stays empty — only for a finished **brew**, never for a steam or flush session, and only while the shot is still unannotated, so nothing is overwritten. If you chose nothing, nothing is written, and the shot's notes open with the defaults as usual.

### Import from kaffeebraun.com

In the Library tab, click **🔗 URL** next to "Add Bean", paste any product URL from [kaffeebraun.com](https://kaffeebraun.com) and press Import. The app fetches the product page server-side and pre-fills the bean form with:

- Name and roaster (auto-set to "Kaffee Braun")
- Aromas as **flavor tags** (chips)
- Origin (Herkunft) — single-country origins are mapped to the structured origin country field (flag + localized name); blends stay in the notes
- Processing method (Aufbereitungsart) — fills the structured processing field
- Roast level label and score

Imported beans show a small **"Imported from kaffeebraun.com · date"** line in the library card so you always know where the data came from and when.

### Import from hoppenworth-ploch.de

The same **🔗 URL** field also accepts product URLs from [hoppenworth-ploch.de](https://hoppenworth-ploch.de) (Hoppenworth & Ploch, Frankfurt). The import uses the shop's structured product data and pre-fills: name (e.g. "Shyira Washed - Ruanda"), roaster, tasting notes as **flavor tags**, **origin country** (mapped from the title), growing **region**, **variety**, **processing**, **roast profile** (from the Espresso/Filter shop tags), and the **decaf** flag for DECAF products. When the shop offers the same bean in more than one size at different prices, a picker asks which size you bought before the form is filled — the chosen size's price and weight are used together, so they always match.

### Import from elbgold.com

The same field also accepts product URLs from [elbgold.com](https://elbgold.com) (Hamburg). Unlike the other two sources, elbgold's product pages carry no structured spec table — the description is free German prose — so the import is **best-effort**: name and roaster ("elbgold") are exact; tasting notes are parsed from a "Noten von …" sentence, or — when that's absent — a fallback keyword scan over the prose following a "Sensorik"/"Geschmack"/"Aromen" heading against a small curated German vocabulary (not exhaustive; some products' wording may still yield nothing); the growing region comes from a "Herkunft – …" heading; origin countries are detected by scanning the full description for coffee-growing country names — up to 3 distinct countries are treated as a genuine blend, more than that is treated as noise (e.g. shop boilerplate) and left unmapped; roast profile comes from the Espresso/Filter shop tags; decaf is detected from the title. Always review the pre-filled form before saving.

### Import from any other shop

The **⚙ Sources** button next to **🔗 URL** opens the import settings panel: each of the 3 built-in parsers above can be disabled, and you can add your own Shopify shop domains — those get routed straight through the Shopify-specific parser below.

For any URL that isn't one of the 3 built-ins or a domain you've added, the import automatically tries, in order, until one succeeds:

1. **Generic Shopify** — every Shopify storefront exposes a `<product-url>/products/<handle>.js` endpoint; if the URL matches, its JSON is parsed the same way as the built-in Shopify shops (name, roaster, description-derived flavors/origins, image, price, size variants). The curated flavor vocabulary now includes more specialty/English terms (lychee, tropical, lactic, guava, passion fruit, papaya, in addition to mango) and is matched heading-agnostically, so shops without an elbgold-style "Sensorik/Geschmack" heading still get flavor tags extracted. The roaster name prefers a real name (`og:site_name` or a header-logo `alt` attribute) over the bare shop hostname when the shop's `vendor` field doesn't read as a real roaster name (e.g. a shop that misuses it for a taste-profile tag). The **producer** field, when present, is now applied to the bean instead of being parsed and silently dropped before reaching the import dialog. The downloaded product image is kept up to **4 MB** (previously capped at 1.5 MB, which silently dropped some real Shopify photos). Some themes render **process/variety/producer/region/origin/elevation/roast type and a brew guide** only into the product page's HTML, not the `.js` JSON — when the JSON leaves those fields empty, a bounded, SSRF-checked second fetch of the product page scrapes accordion label:value lines, the tasting-notes subtitle and any brew-guide recipe block, filling gaps into the bean's notes without ever overwriting a value the JSON already provided; text extraction inserts newlines at `<br>`/`<p>`/`<div>`/`<li>`/heading/`<tr>` boundaries so adjacent block-level content (e.g. "Espresso" / "In: 19.7g" / "Out: 48g") doesn't get silently concatenated into one run-on line. The brew guide's Temp/Time/Ratio lines are additionally mapped into the bean's structured `brewTempC`/`brewTimeS`/`brewRatio` fields (ranges resolved via midpoint) plus a `brewNotes` caveat sentence, the same as the built-in parsers. When the Brew Guide has **more than one recipe block** (e.g. an "Espresso" and a "Milky Espresso" variant), the import dialog additionally offers the extra blocks as opt-in checkboxes ("Also import as recipe", checked by default) — saving the bean also creates a matching entry in the Library's Recipes tab (dose, yield, time, water temperature) for whichever stay checked, instead of silently discarding everything but the one block used for the bean's own fields.
2. **JSON-LD** — many shops embed a `schema.org/Product` block (`<script type="application/ld+json">`) with name, image, description and price, regardless of the storefront platform.
3. **Webpage metadata** — as a last resort, the `og:title`/`og:image`/`og:description` meta tags almost every product page sets, plus `og:site_name` as a roaster guess and `og:price:amount`/`product:price:amount` for price, with the same flavor-keyword and origin-country detection run on the combined text. If that text is too thin to find anything (short, or no origin/flavor hit), the visible page body is scanned as well (capped, preferring a `<main>`/`<article>` container) without discarding anything the meta tags already found.

Prices are stored in euros. When the shop names another currency, the price field stays empty and the form says which currency the shop uses.

The import result shows which of these methods produced the data (e.g. "Source: generic Shopify (shop.example.com)", "Source: JSON-LD (…)", "Source: webpage metadata (…)"). Anything other than a built-in parser is best-effort — always review the pre-filled fields before saving.

Every import is also checked against your existing library for a likely duplicate — the same URL imported before, or a bean with the same name and roaster — and shows a non-blocking "⚠ May already be in your library: …" hint if one is found; you can still import anyway (e.g. a new bag of the same bean).

**When a shop does not allow automatic requests.** Some Shopify shops answer GLP's requests with HTTP 429, while the same address opens normally in your browser. GLP does not disguise itself as a browser. It tells you that the shop does not allow automatic requests right now and, for a Shopify product, offers a link to the product data: open it in your browser, copy all of the text (if the browser shows a formatted view, switch to its raw view first) and paste it into the field below the link. GLP reads the text with the same parser as a normal import, chosen by the address you entered, and fills the form as usual. Text that is not valid product data, or that is longer than 1 MB, gives an error and nothing is saved. For other shops, enter the details by hand or try again later. If a shop blocks only the product data while its product page still shows the details, GLP fills the form from the page and offers the same paste path for the rest. The product photo is downloaded when you save: if that fails, the bean is saved without a photo and you can add your own.

Fetches are hardened against SSRF: only `https://` URLs are accepted, and the target hostname (and every redirect hop) is resolved and rejected if it points at a private, loopback, link-local or carrier-grade-NAT address instead of a public one.

### Coffee flavor wheel

Any bean with tasting-note tags shows the flavor wheel right in its detail sheet, next to its flavours as chips. Tapping the wheel opens a large sunburst chart of the coffee flavor hierarchy — the category structure follows the SCA/WCR *Coffee Taster's Flavor Wheel* (2016); this is our own derived data, translated into all 7 UI languages (DE, EN, IT, FR, ES, NL, PT), not the original artwork. Flavors from the bean's tags are matched against the wheel (exact label in any of the 7 languages, a German alias table for compound/colloquial terms, then word-boundary text containment). Every segment always renders at full saturation in its real category color and carries its own label, rotated to follow its wedge's spoke on the outer two rings (exactly like the printed poster — you tilt your head to read the far side), with ECharts' own overlap detection quietly dropping a label only where a wedge is genuinely too thin to hold legible text. A bean's actual matched flavors (plus their ancestor categories) are called out instead via a bright white glow/border rather than by dimming everything else, so they still pop against the now fully-colored wheel. Flavors that couldn't be matched are listed as plain chips below the chart so nothing gets silently dropped. The wheel modal never scrolls — it always fits the viewport, and can be closed via the ✕ or by tapping outside it. On a phone the wheel grows out of the small wheel in the bean sheet to fill the screen, and shrinks back when closed.

The wheel always opens on the full 9-category overview — the bean's own flavours are labelled and the top categories stay readable, so nothing is hidden. Tap or click any wedge (with sub-flavors) to zoom into it, or any crumb in the breadcrumb above the chart to jump back to it — both work identically on touch and with a mouse. On a wide screen the wheel sits on the left and the matched flavours are listed beside it with their path (for example "Rose · Floral › Flowers"); tapping a row highlights its wedge.

### Barcode and QR scanner

In the Library tab, tap **⬛ Scan** next to "Add Bean" to open the camera scanner.

- **EAN/UPC barcode** (e.g. on a supermarket coffee bag) — GLP looks up the code on [Open Food Facts](https://world.openfoodfacts.org) and pre-fills name, roaster and notes. Specialty coffees are often not in the database; fill in the rest manually.
- **GLP QR code** — scan a QR code generated by another GLP installation for an instant import of name, roaster, roast date and notes.
- Each bean in the library has a **QR button** that generates a shareable QR code encoding its name, roaster, roast date and notes (notes truncated to keep the code reliably scannable).

Works in every current browser and in the Home Assistant Companion apps: GLP uses the browser's native `BarcodeDetector` where available, and otherwise serves its own decoder. **Requires HTTPS** — the camera is only available in a secure context, so a plain `http://` address (for example the Companion app's internal URL `http://<ip>:8123` on your home network) cannot open it. Use an HTTPS address, or use **Take photo** (opens the phone's camera app and reads the barcode from the picture — works without HTTPS), or type the barcode into the field below the camera.

### UI language

GLP ships with seven interface languages selectable in ⚙ Settings → Appearance → Language (a dropdown):

| Code | Language |
|---|---|
| DE | Deutsch |
| EN | English |
| IT | Italiano |
| FR | Français |
| ES | Español |
| NL | Nederlands |
| PT | Português (Brasil) |

The selection is saved in `localStorage`. All UI strings, chart labels, grind recommendations, maintenance reminders, order status messages, and library labels are fully translated in all seven languages. On first launch (before any language has been explicitly chosen), GLP defaults to your browser's language if it's one of the seven above, and to **English** otherwise — never German by default for an unsupported browser language.

**Dates and times** follow your browser's region as well as the interface language: an English interface in Germany shows day-first dates and a 24-hour clock. If the browser's first language names no region, GLP uses the next browser language that has one, then the system setting.

### Light / Dark / Auto theme

GLP has a built-in theme toggle (⚙ Settings → Appearance → Theme) with three options. The choice is saved in `localStorage` and applied immediately. **Dark** is the default; **Light** inverts the grey scale to a white-based palette; **Auto** follows the browser/OS `prefers-color-scheme` setting and switches live if it changes while the app stays open — no reload needed. Auto tracks the browser/OS preference specifically, not Home Assistant's own configured theme, which isn't reliably readable through a plain Ingress-embedded view.

### Accent color scheme

Independent of the Dark/Light toggle, ⚙ Settings → Appearance → Color scheme now offers the same 8 named presets (Amber Americano, Ruby Ristretto, Copper Cortado, Twilight Turkish, Marbled Macchiato, Ember Espresso, Mulberry Mocha, Frosty Flat White) as the per-machine colour theme picker (see [Multi-machine](#multi-machine-v200)) — one shared preset list drives both. The app accent follows whichever machine is currently active in the topbar switcher: if that machine has its own theme set, it overrides this picker live (updating instantly on switch, no reload), with your own pick here used as the fallback whenever the active machine has no theme of its own — same additive behavior as before, just following the active machine instead of always the default one. An existing pick from the old 6-color set (Amber/Ocean/Aurora/Ember/Forest/Crema) is migrated automatically to its nearest new preset on first load. Crema's old special behavior — warming the neutral grey scale itself and pairing with a bundled serif display font for bean names — is gone; Fraunces (SIL Open Font License, served locally, no external font CDN) is now used for bean names in the Library view and on the shareable shot card regardless of accent theme, and every numeric/data display stays in the regular sans-serif font. Each of the 8 presets now has the same hand-audited light-theme text contrast pass the old 6 accents had, so the accent stays readable as text (e.g. star rating, active tabs, sort arrows) in the light theme too.

### Holiday decoration

From December 1 to December 31 the app puts up a small decoration, every year: light snow, a tree and a snowman with a coffee cup in the bottom left corner, and a sleigh full of coffee sacks that crosses the top once after the app starts. In the strip at the bottom a small train with presents, an espresso machine, a grinder and coffee sacks runs back and forth between two tunnels; it stops while a shot is running. The snow never blocks a tap and pauses while a shot is running. If your device asks for reduced motion, only the tree, the snowman and a standing train are shown. Switch it off under ⚙ Settings → Appearance → Holiday decoration; the choice is saved in `localStorage` for this device only. The ordering kiosk stays undecorated.

### Achievements (stamp card)

A dedicated **Achievements** view shows a printed-cardboard "stamp card": 64 badges across 8 categories (basics, craft, beans, endurance, moments, care, house and a secret category), each unlocked automatically as you brew — no manual claiming. Unlocking is event-driven (checked right after a shot, maintenance entry or library change) plus a one-time retroactive pass over your existing history the first time the view loads, so upgrading doesn't leave earlier shots uncounted. Every badge field is pre-printed identically; only the stamp — a rough ink mark, slightly askew at a fixed angle per badge — distinguishes earned from unearned. Secret badges show only a "?" until unlocked; their name and description never reach the browser before that. A category with every badge earned gets a diagonal, dated "Full" overprint. There is no level, rank or point score — it's a keepsake, not a leaderboard. Achievements are per-install, not per-machine: multi-machine setups share one collection.

The top of the page says how many stamps you have collected and names the stamp you are closest to, with its progress. Chips below the title switch between the eight categories, and **All / Collected / Open** dims the stamps that do not match, so the card stays whole. A click on a stamp opens what it is for and when you earned it, or how far along you are. **Almost there** lists the next stamps you are closest to with a progress bar, and **Recently stamped** the last five you earned; a click on a row opens the same details. On a wide screen both lists sit next to the card.

### What's New (in-app changelog, v2.28.0)

⚙ Settings → **What's New** shows the last 8 GLP releases, newest first, each with a short list of highlights — so you can see what changed without leaving the app or digging through GitHub. This card is a curated, hand-maintained subset (`public-src/shared/whats-new.ts`) rather than a rendered copy of the full history: **`CHANGELOG.md` stays the source of truth** for every change ever shipped; the in-app card only ever shows a short highlight per release, capped at the last 8. Highlight text is English-only regardless of your UI language — only the card's own title and description are translated, the same approach taken for shot annotations and tasting notes.

### In-app popups

GLP can open a short popup for two things: what an update brought, and achievements you have just earned. What's New appears once per new version and not again on your other devices, and a new install starts without one. Achievements are checked when the app starts and after a new shot. Several at once are listed together in one popup, and achievements you already had before never pop up. A popup waits while a shot is running or another sheet or dialog is open, and two popups open one after the other. ⚙ Settings → Notifications → **Popups** has a master switch and one switch each for What's New and achievements, all on by default. Your choices follow you across devices.

### Shot logging defaults

⚙ Settings → Coffee → **Shot logging defaults** lets you configure optional default values for Drink Type, Coffee/Bean, Basket, Puck Screen, Grinder and Dose — the fields most home baristas re-enter identically on every shot with a single primary setup. Leave any field blank to keep selecting it manually as before. A configured default is auto-prefilled the moment you open a brand-new, not-yet-annotated shot's panel; every prefilled field stays fully editable, and it never touches a shot that already has any annotation data, even a single field. The defaults follow the library: a renamed bean is prefilled with its new name, and a deleted bean, basket or puck screen is no longer prefilled.

The **Grinder** field lists the grinders in your library and sets your one default grinder, marked **Default** under Library → Grinders. A new shot opens with it, and picking a bean, **Clone last**, guided dial-in and the Live tab's pre-shot setup start with the same grinder and take the grind setting only from its own history for that bean: its shots or its saved known grind setting. With no history on that grinder the field stays blank, so a setting from another grinder's scale never ends up under this one. Shots remember a grinder by name, so a renamed default starts blank until it has new shots. Without a default grinder, everything works as before. A grinder name saved here earlier becomes the default if it matches a grinder in your library; if it does not, it stays selected and keeps filling new shots.

### Bean freshness

⚙ Settings → **Bean freshness** sets the four day bounds that separate the freshness bands (degassing until, peak from, peak until, fading until) and the grams below which a tracked bag counts as running low. Both used to be fixed values; the card makes them yours. A bean can also carry a **roast level** (light, medium-light, medium, medium-dark, dark) in its edit form. The card's level picker edits each level's own window set, and a bean without a level keeps using the global set — a bean *with* a level uses that level's window even if you have tuned the global set. The low-stock grams stay global and are never overwritten by a level reset. Every level ships with a suggested window that gives the beans real rest — even a dark roast is not treated as peak within the first week — and you can tune any level in the card. On top of that, a bean can set an optional **best for use** from/until range, which replaces the peak band for that one bean while keeping its level's degassing/fading bounds. The badge on a bean, the degassing tracker in a shot's annotation panel and the "bean running low" notification all read these settings, and the badge tooltip names which layer supplied the window (a roast level, a custom window, or the global set). Everything is stored with your other shared UI preferences — so it follows you to another device and travels with a backup. Beans without a roast level keep the behaviour every earlier version had (the global 4 / 7 / 21 / 35 days and 100 g).

Where the built-in values come from: only the direction is well established — a darker roast is more porous and releases CO₂ faster, so each step down the scale opens the peak earlier and also ends it sooner. The days themselves are a cautious starting point rather than a measurement. Early discussion of this feature put a dark roast's peak at roughly days 4–7, but a bag that young still tastes of degassing to many, so every suggestion opens its peak later than that. Nothing here is fixed: each level's window is a starting point you can tune in the card, and a bean with its own **best for use** range overrides the peak for that bean alone. The shipped suggestions are:

| Roast level | Degassing until | Peak from | Peak until | Fading until |
| --- | --- | --- | --- | --- |
| Light | 14 | 21 | 45 | 70 |
| Medium-light | 10 | 17 | 38 | 58 |
| Medium | 8 | 13 | 30 | 48 |
| Medium-dark | 6 | 10 | 24 | 38 |
| Dark | 5 | 8 | 18 | 30 |

### Backup & Restore

⚙ Settings → Data → **Backup & Restore** opens a modal for downloading or restoring your GLP database as a **ZIP file**: `backup.json` (shots including trash, annotations, the coffee library — beans, grinders, recipes, milks, baskets, puck screens — maintenance tasks and the maintenance log, orders, all configured machines, and app settings such as order menu/notification routing/import preferences/MQTT transport settings) plus every shot/bean/grinder/basket/puck-screen photo as a real image file alongside it (together with its uncropped original where one is stored, so a restored photo can still be re-cropped), openable with any normal file browser or archive tool — not re-encoded into the JSON.

**Selective sections.** Six independent sections — Shots & library, Maintenance, Orders, Machines, Settings, and API token & MQTT login (below) — can each be included or skipped, for both export and restore. A scoped restore only touches the sections you selected; every other section in your database is left exactly as it was, not wiped. Restoring a scoped backup file without re-selecting sections falls back to whatever it was scoped to on export.

**Preview before restoring.** Before you confirm a restore, the modal shows exactly what would change — how many shots, maintenance rows, orders and machines would be applied (and how many would be skipped as invalid), and whether a given passphrase can actually decrypt the secrets section — computed by running the real restore's own validation, without writing anything yet. Once a restore completes, the result message lists every restored section with its count, and the page reloads automatically after you dismiss it, so everything you just restored shows up right away.

**API token and MQTT login, encrypted with a passphrase you choose.** Both are excluded from the backup by default: the API token grants full API access (including the restore endpoint itself) and the MQTT username/password are real broker credentials, and this file routinely ends up in Downloads or synced to cloud storage. Check the "API token & MQTT login" section and enter a passphrase to include them, encrypted (AES-256-GCM). You'll need the same passphrase to restore them — GLP never stores it anywhere, so if you forget it, the rest of the backup is still fully usable, only the token and MQTT login can't be restored from that file. The MQTT login is only included when you open GLP through Home Assistant. A wrong or missing passphrase never blocks the rest of a restore.

**MQTT settings stay with this install.** A restore keeps this install's MQTT broker settings and MQTT login by default, so a test or second install restored from your backup does not publish to the same broker topics as the original. When the backup carries MQTT settings, the restore window shows a warning and the option "Also restore MQTT settings from the backup"; check it only if the backed-up install no longer runs, for example when you move to new hardware. The MQTT login from the encrypted section follows the same choice.

**MCP and machine control are never restored.** The MCP access settings and the switch that lets GLP control a machine are not part of the backup, so a restore can never turn on remote access by itself. Set them again after moving to a new install.

**Older backups** (`.json` files downloaded before the ZIP format, and even older ones from before selective sections existed — see `CHANGELOG.md`) still restore normally; you don't need to re-export anything already saved. The very oldest `.json` backups (from before sections/photos/maintenance/orders/machines/settings were part of the export at all) contain shots, annotations, the coffee library and blocklist only — that older data was never captured and can't be recovered from those specific files. Take a fresh backup after upgrading if you rely on the newer sections.

**Home Assistant backups include the app's data.** When Home Assistant backs the app up, it stops the app for the few seconds the backup takes and starts it again afterwards, so the database inside the backup is always consistent. Shots the machine makes during those seconds are imported by the next sync.

### Donate shots for score research

⚙ Settings → Data → **Donate shots …** saves an anonymised JSON file of your rated shots (rated 1 to 5 stars) that you can post yourself in the `#shot-donations` channel on the [GLP Discord](https://discord.gg/CbPtWXKRev) to help calibrate the shot score for more profiles and both machine types. GLP sends nothing by itself: no upload, no telemetry.

**Choosing and confirming.** Pick all rated shots or the shots since a date; the dialog shows how many shots the file holds and what is and is not in it; the file is saved only when you press Download file. Once posted, the file is public and may be used to improve the score.

**In the file (format `glp-shot-donation`, version 1).**

- The machine type: Gaggiuino or GaggiMate.
- The recorded series: time, pressure, pump and weight flow, weight, temperature, the target pressure, flow and temperature, water pumped and the phase index.
- The phase changes (time, phase number, exit reason, without phase names) and the final exit reason.
- For Gaggiuino shots the profile structure: phase type, target curve, start, end, time and volume, restriction, stop conditions, skip, the water temperature per phase and for the profile, the recipe and the global stop conditions. GaggiMate shots carry no profile.
- The rating, the taste tag (sour, bitter, balanced or thin), dose, yield, TDS, drink type (the six built-in drinks by name, every custom menu drink as `other`), the bean's roast level and its age in days.
- The score of every score model.
- The app version.

**Not in the file.**

- The profile, phase, bean, roaster, grinder and every other library name.
- Notes, grind setting and any other text you typed.
- Photos.
- Dates and times of shots.
- Shot and machine ids, machine names and addresses.
- Settings, tokens and passwords.

**Grouping and repeated donations.** Each profile gets a profile key, a hash of its structure, so shots on the same profile group together without its name; renaming a profile keeps the key, changing a phase changes it. Each shot gets a random-looking key and the file a donation id, both derived from a random secret created on your first donation and kept only in this install's database (never in a backup), so repeated donations can be matched without telling anyone which shot or install they come from. A new install, or a restore onto a new install, starts a new secret.

### Energy and cost per shot (Gaggiuino)

A Gaggiuino machine whose firmware reports an energy meter lets GLP record how much energy each brew used. The shot page shows it in the **Process** group as **Energy**, with the change against the previous shot, and the comparison of two shots shows both values. The figure is the difference of the machine's own meter between the start and the end of the brew; heating up and idling are not part of it. Shots GLP did not watch live, and shots from machines without a meter, show no energy row.

The cost next to it needs an electricity price. Set it under **Settings → Machines → Electricity price (€/kWh)**; it then counts for every shot, old ones included. With the field empty, GLP uses the price set on the machine at the time the shot was imported. Without either price, only the energy is shown.

**Analytics → Energy** adds up everything the machine used, heating up and idling included: the total of the selected period with its cost, and one bar per day (7 and 30 days) or per week (longer periods). Recording starts with the first version that has this view and only while GLP is running: what the machine uses while GLP is stopped is missing. A day without a price leaves the total without a cost. The daily totals are not part of a GLP backup, and they are deleted with their machine.

The **Live** tab shows the machine's current power draw in watts, while idle or heating up and during a shot.

Over MCP, `get_shot` and `compare_shots` report the same values.

### Machine settings backups

**Backups** in the ⋯ menu of a Gaggiuino or GaggiMate machine under Settings → Machines opens that machine's backup history: its settings and profiles. A Gaggiuino delivers them in its own backup format, for a GaggiMate GLP builds the file itself.

- **Automatic.** GLP backs each machine up daily (or weekly, or never; set it per machine under "Automatic backups") the first time it is reachable and idle, and stores a new backup only when something changed. It keeps the last 10 automatic backups by default (1–100). After you lower the number, older automatic backups are removed with the next automatic backup.
- **Before every firmware update** GLP stores a backup. If that fails, the update does not start; you can still confirm updating without a backup.
- **Back up now, download and upload.** A downloaded Gaggiuino file contains the machine's Wi-Fi password and MQTT login in plain text, so GLP asks before saving it; if you did not open GLP through Home Assistant, or the machine is not reachable, the file has no passwords. Uploaded files are checked, and their passwords are not stored.
- **Compare** two backups to see in plain words what changed: settings, profiles and their phases, the default profile and the firmware.
- **Restore** sends a backup back to its machine, which then restarts. GLP first saves the machine's current state as a new backup and keeps the machine's current Wi-Fi and MQTT settings. It refuses while the machine is brewing, steaming, descaling or updating, or while GLP still has profile changes for it that have not been sent.
- **Passwords are never stored.** Wi-Fi, MQTT and visualizer/profiler credentials, also those of every Cafe Mode user, are removed before a backup is saved and are taken fresh from the machine only for a download or a restore.
- **Manual, uploaded and pre-update backups stay until you delete them.** Deleting a machine keeps its backups: they appear under "Backups of deleted machines" in the Backups sheet of every machine of the same type, where you can download, delete or restore them onto the one you choose. A backup never goes onto the other machine type.

**On a GaggiMate** (firmware v1.9.0 or newer) a few things differ:

- A restore needs **Machine control** switched on, and is also refused while the machine flushes, grinds or is in hot water mode.
- Its files never contain a password, not even when downloaded. The Wi-Fi name, the network name, the whole MQTT connection and the address of a smart plug for the grinder are left out too, so a restore never changes them. After replacing the display, set these up by hand first.
- Profiles that are not in the backup stay on the machine.
- The machine's own backflush and descaling counters are kept in the backup but not written back, and a changed counter alone does not make a new automatic backup.
- If the firmware ever sends an unknown setting that looks like a password, GLP makes no backup until a GLP update knows it.

Machine backups are part of GLP's own backup (Machines section). Gaggiuino firmware main-8aaf6f0 or newer is required, and the newest firmware (main-7cb0a86) is supported.

### HA theme

A matching Home Assistant theme (`glp-ha-theme.yaml`) is included in the repository root. It provides **GLP Dark** and **GLP Light** variants for the full HA interface (sidebar, cards, inputs, switches, status colours).

**Installation:**
1. Copy `glp-ha-theme.yaml` to `config/themes/` in your HA config directory (create `themes/` if it doesn't exist).
2. Add `themes: !include_dir_merge_named themes` to `configuration.yaml` and restart HA once.
3. In your HA profile select *GLP Dark* or *GLP Light*.

### ALERTua/hass-gaggiuino compatibility

As of glp-integration v1.9.0, you no longer need to install [ALERTua/hass-gaggiuino](https://github.com/ALERTua/hass-gaggiuino). The GLP integration covers the same machine sensor set plus all GLP-specific sensors:

| Entity | glp-integration | hass-gaggiuino |
|---|---|---|
| `select.…_profile` | ✅ `select.gaggiuino_profiler_profile` | `select.gaggiuino_profile` |
| Temperature (live) | ✅ `sensor.…_machine_live_temperature` | ✅ |
| Target Temperature | ✅ `sensor.…_machine_target_temperature_live` | ✅ |
| Pressure (live) | ✅ `sensor.…_machine_live_pressure` | ✅ |
| Water Level | ✅ `sensor.…_machine_water_level` | ✅ |
| Weight (live) | ✅ `sensor.…_machine_live_weight` | ✅ |
| Uptime | ✅ `sensor.…_machine_uptime` | ✅ |
| Active Profile | ✅ `sensor.…_machine_live_profile` | ✅ |
| Brew Switch state | ✅ `binary_sensor.…_brew_switch` | ✅ |
| Steam Switch state | ✅ `binary_sensor.…_steam_switch` | ✅ |
| Shot count, score, maintenance, preheat … | ✅ (GLP-specific) | ✗ |

The profile endpoint design in GLP was inspired by the pioneering work in ALERTua/hass-gaggiuino. Thank you to [@ALERTua](https://github.com/ALERTua) for the original integration.

For full documentation — features, live mode, analytics, shot score, exports, compatibility — see the [Wiki](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki).

## Verify the image

Every released image carries a signed build attestation that ties it to this repository's release workflow and the exact commit it was built from, plus an SBOM listing its packages. To check an image before or after installing it, use the GitHub CLI:

```bash
gh attestation verify oci://ghcr.io/mxkissnr/gaggiuino-local-profiler/amd64:<version> --owner mxkissnr
```

Replace `amd64` with `aarch64` or `armv7` for other architectures. A failed verification means the image was not built by this repository's workflow; do not run it.

## Community and support

Questions, help, sharing shots, beans and profiles, and release announcements: [GLP Discord](https://discord.gg/CbPtWXKRev). Confirmed bugs and tracked feature requests: [GitHub issues](https://github.com/mxkissnr/gaggiuino-local-profiler/issues). Security problems only through a [private security advisory](https://github.com/mxkissnr/gaggiuino-local-profiler/security/advisories/new).
