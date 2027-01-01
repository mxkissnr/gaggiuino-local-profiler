> **Language:** **English** | [Deutsch](Troubleshooting-de)

# Troubleshooting

## GLP does not reach the machine

Open **Settings → Machines** and use the connection test. It names the reason.

1. Is the machine switched on and in the same network?
2. Enter its IP address instead of a name. Names ending in `.local` often do not work inside a container.
3. Is the machine type right, Gaggiuino or GaggiMate?

GLP connects from the server it runs on. So the machine's page can open in your browser although GLP does not reach it. For Docker, see [how to test from inside the container](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#the-machine-is-not-reachable).

## New shots do not appear

- **Wait a moment.** On other machines than the default one, shots arrive with the next regular sync, see `sync_interval` in the [options](Configuration#options).
- **Does Settings → Machines show "Sync paused"?** This happens after the machine's SD card was replaced or its shot counter was reset. **Import new shots** continues the sync. Your existing shots stay as they are. This cannot be undone.
- **Did you delete the shot in GLP?** Deleted shots do not come back. Look in the trash.

## A shot shows "Date unknown"

The machine's clock was not set. Set it, and new shots get the right date. Shots without a date do not count in the statistics.

## A shot has no score

It was shorter than 8 seconds, or no water flowed. See [Shot Score](Shot-Score#when-there-is-no-score).

## The Live tab is missing

If a power switch is set for the machine, the tab only appears while that switch is on. Check the switch under **Settings → Machines**.

## The camera does not open

Browsers allow the camera only over HTTPS. Open Home Assistant through its HTTPS address, or use a photo instead.

## The page on port 8099 does not work

| Message | What to do |
|---|---|
| The host name is refused | Add your domain to `allowed_hosts` in the [options](Configuration#options) |
| Direct access is off, or error 401 or 403 | `expose_api_port` is off. Use GLP through Home Assistant, or [switch it on again](Data-and-Security#closing-the-port) |

## Still stuck?

Search the [GitHub issues](https://github.com/mxkissnr/gaggiuino-local-profiler/issues) or ask on the [Discord](https://discord.gg/CbPtWXKRev). For a bug report, please add the GLP version, the machine's firmware and a log:

- **Home Assistant:** open the GLP app page and its **Log** tab.
- **Docker:** see [Logs](Configuration#logs).

Check the log for private details, such as addresses, before you share it.
