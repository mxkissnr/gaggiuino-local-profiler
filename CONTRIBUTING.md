# Contributing

Bug reports, feature ideas and pull requests are welcome!

Working with an AI coding agent? Point it at [AGENTS.md](AGENTS.md), the short checklist every pull request has to meet.

The [roadmap board](https://github.com/users/mxkissnr/projects/2/views/2) shows what is planned for the next release, what comes later and
where help is wanted.

## Workflow

1. **Open an issue first** — describe the bug or feature before writing any code
   (no PRs without a linked issue)
2. **Claim the issue** — tell us you want to work on it, see
   [Claim before you build](#claim-before-you-build) below
3. **Fork & branch** — `fix/…` or `feat/…`
4. **Target the right branch** — open the PR against `dev`, or against the feature branch named
   in the issue when the issue belongs to a feature, such as the score epic. See
   [Which branch?](#which-branch) below
5. **Implement with tests**
6. **Open the pull request** — see [Pull requests](#pull-requests) below

See [docs/MAINTAINING.md](docs/MAINTAINING.md) for release and branch maintenance.

### Claim before you build

So that nobody builds the same thing twice, say so before you start:

- On a new issue, tick "I plan to open a pull request for this myself".
  On an existing issue, leave a comment.
- A maintainer assigns the issue to you. If an issue already has an assignee,
  someone is working on it, so please ask there first. A feature may also need
  a short agreement on the approach before you build it.
- If there is no pull request or update for 14 days, we will ask how it is
  going. Without a reply, the issue becomes free again. No hard feelings: you
  can claim it again at any time.

Claiming an issue reserves the work, nothing more. It gives no extra
permissions, and your pull request goes through the same CI approval and
review as any other.

Looking for a place to start? Try issues labelled
[`good first issue`](https://github.com/mxkissnr/gaggiuino-local-profiler/labels/good%20first%20issue)
or [`help wanted`](https://github.com/mxkissnr/gaggiuino-local-profiler/labels/help%20wanted).

### Which branch?

`main` stays the default branch because Home Assistant's app store reads the default branch, so
contributors pick `dev` as the PR base by hand.

| Branch | Holds | Open PRs against it? |
|---|---|---|
| `main` | released versions only | No — only the release PR from `release/vX.Y.0` |
| `dev` | exactly what the next release ships | Yes — fixes and small features go here |
| `feature/*` | a large change that may ship in a later release | Yes — when the issue belongs to that feature |
| `release/*` | a release in acceptance, or a patch line | No — maintainers cut and merge these |

Branch protection enforces these bases. `dev` and `feature/**` require the CI checks
**Test and build**, **Go backend test/vet/build/vuln gate** and **E2E smoke test**; `dev`
additionally requires **Analyze (go)**, **Analyze (javascript-typescript)**, **AI
assistance disclosure present** and **Docker image build+smoke test (amd64)**. `main` and
`release/**` require everything `dev` requires plus the arm64 and armv7 Docker image smoke
tests (`Docker image build+smoke test` per architecture). Force-pushes and branch deletion
are blocked on protected branches.

## Pull requests

Every PR must:

- **Link an issue** — `Closes #N` in the description (no PRs without a linked issue)
- **Do one thing** — keep the diff focused; split unrelated changes
- **Use a Conventional Commits title in English** — `feat:` `fix:` `docs:` `chore:` `refactor:` `test:` `build:`
- **Explain what and why** in the description, not just what
- **Pass CI** — lint, tests and build green before requesting review
- **Add a changelog fragment** in `gaggiuino-local-profiler/changelog.d/<issue>.<added|changed|fixed|removed|security>.md` for user-visible changes. One bold sentence ending with `Closes #N`. Never edit `CHANGELOG.md` directly.
- **Include before/after screenshots** for UI changes
- **Disclose AI assistance** — see below
- **No real names** in commit messages, PR text, code comments or docs

### AI assistance

Be transparent about AI tool use so reviewers know what they are reviewing.

- **Per commit (machine-readable, required):** every commit an AI tool helped write carries a
  trailer, e.g. `Co-Authored-By: Claude <noreply@anthropic.com>` or
  `Co-Authored-By: Copilot <198982749+Copilot@users.noreply.github.com>`. For this repo the
  Claude trailer names the specific model, e.g. `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`.
- **Per PR (summary, required):** the "AI assistance disclosure" section of the PR template —
  one of `none` / `assisted` / `substantial` / `generated`, plus the tool and model names.

CI blocks the PR until the disclosure section is filled in, and fails on a contradiction
(commits carry an AI trailer while the PR claims `none`).

## Reporting a bug

Include:
- App version (visible in the HA app info page)
- Expected vs. actual behaviour
- Relevant Home Assistant log output (`Settings → System → Logs`)

## Code notes

| Area | Details |
|---|---|
| Backend | Go — `gaggiuino-local-profiler/go/` (`cmd/server` entrypoint, one `internal/<domain>` package per concern; see `go/README.md`) |
| Frontend | SPA source is `gaggiuino-local-profiler/public-src/` (views/, components/, i18n/, main.ts, shared/); the production bundle is built from Go into `go/internal/webapp/dist/`, which the server embeds via `//go:embed`. See [Frontend build](#frontend-build) — `npm`/Vite is the local dev server only |
| Routes | Each `internal/<domain>` package registers its own HTTP routes (`RegisterRoutes`), wired together in `go/cmd/server/main.go` |
| Storage | SQLite (`go/internal/db`, `modernc.org/sqlite` — pure Go, no CGo) at `/data/glp.db` for shot data **and** machine config (the `machines` table is the source of truth — see [CLAUDE.md](CLAUDE.md#key-conventions)); `/data/*.json` for token, preheat state, profile cache, and `options.json` (a tracked *input* to the machine registry, adopted on start — not live config, see `go/internal/machines`) |
| Translations | UI strings via `t()` + `TRANSLATIONS` object (DE/EN/IT/FR/ES/NL/PT) — add all 7 languages for new keys |
| URLs | Always relative (no leading `/`) for HA ingress compatibility |

## Connecting another machine

A machine project sends its shots to GLP from its own firmware or a small bridge program, following the [open interface guide](docs/open-interface/README.md). GLP takes no adapter code. What a pull request can add:

- the project's line in the guide's list of compatible projects
- an example shot of the machine as `gaggiuino-local-profiler/go/internal/ingest/testdata/shots/<project>.json`; the tests in that package pick it up by themselves

If the format cannot carry something your machine measures, open an issue first.

## Large files

`gaggiuino-local-profiler/public-src/views/analytics.ts`,
`gaggiuino-local-profiler/public-src/main.ts` and
`gaggiuino-local-profiler/go/internal/system/poll.go` are oversized. When a PR changes one of
them substantially, move the part it touches into its own module in the same PR. Do not open PRs
that only reorganize these files.

## Frontend build

The SPA is built two different ways, for two different purposes — they no longer share a tool:

| Purpose | Command | Tool |
|---|---|---|
| Production bundle (Docker image + CI, embedded via `//go:embed`) | `make -C go frontend`, or `go run ./cmd/frontend-build` from `go/` | esbuild's Go API (`go/cmd/frontend-build`) — no Node involved |
| Local dev server with HMR | `npm run dev` | Vite |

`go/cmd/frontend-build` reads `public-src/index.html`, bundles `public-src/` into `go/internal/webapp/dist/`
(with hashed filenames and relative `./assets/...` URLs, both load-bearing for HA ingress — see #797),
and rewrites the module `<script>` tag the way Vite's HTML plugin used to. The Dockerfile's builder
stage and `scripts/e2e-harness.mts` both call it, so the shipped image and the E2E server embed the
same bundle.

Node is therefore a **local-dev-only** dependency: it is not in the image and not in CI's build gate
(`npm ci` there is only for lint/vitest/Playwright). `npm run build` still exists if you want to diff
Vite's bundle against the Go builder's, but nothing shipped uses it.

Note that `make -C go frontend` overwrites the committed `go/internal/webapp/dist/index.html`
placeholder, so `git status` will show the dist tree as modified afterwards — `git checkout --
gaggiuino-local-profiler/go/internal/webapp/dist` puts it back (the e2e harness restores it itself).

### HA-ingress gate for a frontend change

`go/cmd/server/smoke_test.go`'s `TestIngressSmoke_*` set is the gate #797 established and #1033
re-uses (no leading-slash `href`/`src`/`action`/`hx-*`, relative `Location`, PWA gating, SSE
unbuffered, ingress auth). It resolves `//go:embed all:dist` at **compile time**, so it only
exercises the bundle that happens to be in `dist/` — run it with the real one in place, not against
the 810-byte placeholder that a bare `go test ./...` sees:

```sh
make -C go frontend
(cd go && go test ./cmd/server/ -run TestIngressSmoke -v)
git checkout -- gaggiuino-local-profiler/go/internal/webapp/dist
```

`scripts/e2e-harness.mts` does both halves on its own (builds the bundle, boots the real server,
restores the placeholder), which is why the E2E job asserts against the real bundle.

## Screenshots

`gaggiuino-local-profiler/scripts/screenshots.mts` regenerates `docs/screenshots/*.png` for the
README and wiki; run it from `gaggiuino-local-profiler/`:

```sh
node scripts/screenshots.mts [path/to/wiki-repo]
```

It needs `npx playwright install chromium` once beforehand. With the optional wiki-repo argument
it also copies the PNGs into that repo's `images/`.

After writing the PNGs the script records the `public-src/` git tree it rendered from in
`docs/screenshots/.source-tree` (`dirty` instead when `public-src/` has uncommitted changes).
Commit that file together with the screenshots: `npm run release:check` accepts it as proof that
the images match the current UI when it still equals `HEAD:public-src`, which is what lets a
byte-identical regeneration pass check 3 without needing a new PNG commit (#1867).

By default the views are rendered from the sanitized demo backup committed at
`gaggiuino-local-profiler/demo/glp-demo-backup.zip`, so a plain run and a release run both produce
screenshots of realistic data. To use a different backup (created via Settings → Backup in the
app) point the script at it:

```sh
GLP_SCREENSHOT_BACKUP=/path/to/backup.zip node scripts/screenshots.mts
```

The zip is restored into the throwaway instance through the app's own `POST /api/restore`; a
restore that fails aborts the run. If `GLP_SCREENSHOT_BACKUP` is unset and the committed demo zip
is missing, the script falls back to the built-in demo seed. `gaggiuino-local-profiler/scripts/*.zip`
is git-ignored, so keep a personal backup there or outside the repo — never commit it. Review the
resulting PNGs for personal data before committing them.

Every PNG comes from the one instance loaded for the run (the restored backup by default, the
built-in demo seed as fallback). For `orders.png` the script first places three demo orders through
the instance's API, so the queue is never empty; `live.png` shows the offline state, because the
throwaway instance has no machine to reach.

### README images fill their frame

The six images in the README screenshot table must show the app up to the frame edges, not a band
of empty app background below a short view (#2189). Each of those views is captured in a state that
fills the 1400×900 window: the library with its "Empty & archive" fold open, the bean sheet with its
current bag expanded, Analytics at its top and at the machine comparison, Maintenance with its task
list and log. The flavor wheel is cropped to the wheel dialog at the same 14:9 aspect ratio instead
of showing the dimmed page around it.

After each of those captures the script measures, in the page, the lowest visible content (text,
images, charts, controls) inside the view, sheet or dialog the image shows. When more than 10 % of
the image height below it is empty, the run still writes every PNG for inspection, then exits with
an error that names each such view, before it updates `.source-tree` or copies anything into the
wiki. Fix such a failure by giving that view a fuller state in the script, not by raising the limit.
A new image in the README table needs its own fill check in the script; the unit test of the check
fails until it has one.

## Demo fixtures

`gaggiuino-local-profiler/scripts/demo-fixtures.mts` records a static snapshot of every API
response the SPA needs, so the demo can later be served from GitHub Pages with a service worker
instead of the Go backend (#1193). Run it from `gaggiuino-local-profiler/`:

```sh
npm run demo:fixtures
```

It boots the same throwaway server as the screenshots, restores the sanitized
`demo/glp-demo-backup.zip` (override with `GLP_DEMO_BACKUP=/path/to/backup.zip`), places a few
pending orders so the Orders view is not empty, and then drives headless Chromium through every
view at desktop and phone width. Anything the SPA did not request is filled in from the GET
operations in `go/internal/system/openapi.yaml`. The result goes to `demo/fixtures/`: a
`manifest.json` plus one file per response. That directory is git-ignored — it is a regenerated
artifact, not source. Before writing anything the script scans every text response for leaked
personal data (IP literals, e-mail addresses, long hex blobs) and aborts on a hit, so a run that
passes is safe to serve but never committed. Like `screenshots.mts` it needs
`npx playwright install chromium` once.

## Performance comparison

The manually triggered `perf-compare` GitHub Actions workflow measures the same
workload against two images — a base ref (for example the previous release tag)
and a head ref (the release candidate) — runs them one after the other on the
same runner, and writes a Markdown table. It only runs in GitHub Actions, never
on a local machine, and it is not a pull-request gate; it feeds the release
acceptance pass (#1558). Start it from the Actions tab or with
`gh workflow run perf-compare.yml -f base=v3.4.0 -f head=dev`; the table lands in
the run's job summary and both JSON files in its `perf-compare` artifact.

The three Node scripts it runs can also be called by hand from
`gaggiuino-local-profiler/`:

```sh
npm run perf:dataset -- --shots 5000 --out /tmp/dataset.zip
npm run perf:measure -- --base-url http://127.0.0.1:8099 --ref v3.5.0 --out /tmp/head.json
npm run perf:compare -- /tmp/base.json /tmp/head.json
```

`perf:dataset` grows the committed demo backup
(`gaggiuino-local-profiler/demo/glp-demo-backup.zip`, overridable with
`--input`) to the requested shot count with a seeded generator (default 5000
shots, seed 1558), so the same input and seed give a byte-identical ZIP. That
demo ZIP is only read — the scaled result is written to the `--out` path, never
back into the fixture. `perf:measure` optionally restores that ZIP
(`--restore <zip>`) and times the shot list, a shot detail with its curve, the
full `/shots.json` history the statistics page loads, and the library,
maintenance, achievements and status endpoints, each as median and p95 over
`--runs` runs (default 30, after `--warmup`, default 3). It also measures the
built frontend bundle size: every same-origin script, stylesheet and
modulepreload the index page references, plus the total.

`perf:measure` takes the API token from `--token <value>`, else the environment
variable `GLP_PERF_TOKEN`, and otherwise fetches `GET /api/token`. When GLP runs
as a plain Docker container outside Home Assistant that endpoint is refused
(`expose_api_port`), so pass `--token` or `GLP_PERF_TOKEN`; the token is sent as
`x-glp-token` on every request, including `POST /api/restore`.

The workflow merges its own container metrics (startup time until `/api/status`
answers, image size, and idle CPU, idle memory and peak memory from the
container's cgroup), measured outside Node, into the same JSON with `jq`. Every
metric has one shape:
`{ "value": number, "unit": "ms" | "bytes" | "%", "better": "lower" | "higher" }`.

`perf:compare` prints `Metric | Base | Head | Change (%)`. A row whose change is
worse than `--threshold` percent (default 15) in the metric's `better` direction
is marked `review`; a metric present in only one file is listed with `n/a`. The
command always exits 0 — a regression is a review item, not a failure.

Lighthouse is deliberately not measured: its run-to-run noise on CI runners is
well above the 10 % the issue asks for, so a 15 % threshold could not tell a
real regression from noise. Bundle size and the API timings above cover the
frontend instead.

## Dependency updates

THIRD_PARTY_NOTICES.md (in gaggiuino-local-profiler/public-src/public/) names every library the app bundles and every Go module compiled into the server, each at its exact version, and two tests guard it. Renovate does not edit that file, so a pull request that bumps a runtime dependency turns those tests red. Fix it on the branch with one command and commit the result:

    cd gaggiuino-local-profiler
    npm ci
    npm run notices:sync

The script reads the versions from package-lock.json and from `go list -deps` (the same set the tests check, for the three image architectures) and rewrites only the version numbers of existing headings, including the pkg.go.dev licence link of a Go module. It needs the Go toolchain on PATH. When a package or module is new or gone it leaves it alone, prints the heading to add or remove and exits non-zero: a new library needs a person to check its licence and add the licence text by hand.

## Versioning

`MAJOR.MINOR.PATCH` — patch for fixes, minor for new features. `gaggiuino-local-profiler/config.yaml`'s `version:` is canonical; three more spots must be bumped to match it in the same commit: `package.json`, `go/internal/system/version.go` (`glpVersion`) and `go/internal/backup/bundle.go` (`glpVersion`). `test/version-sync.test.ts` and `scripts/release-check.mts` enforce the match.
