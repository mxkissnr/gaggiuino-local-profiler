# Development Stats

Generated 2027-01-01 by `scripts/dev-stats.mts`. Re-run it any time to refresh these numbers — they are computed live from git history, not hand-maintained.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Timeline

The GLP ecosystem (this app + 3 companion repos) has been in development since **2026-05-20** — **227 days** as of the last commit (2027-01-01).

| Repo | First commit | Last commit | Commits | AI co-authored |
|---|---|---|---|---|
| gaggiuino-local-profiler | 2026-05-20 | 2027-01-01 | 2575 | 2102 (82%) |
| glp-integration | 2026-05-22 | 2027-01-01 | 368 | 254 (69%) |
| glp-lovelace-card | 2026-05-24 | 2026-10-20 | 179 | 130 (73%) |
| glp-order-card | 2026-05-25 | 2026-10-20 | 164 | 116 (71%) |
| **Combined** | **2026-05-20** | **2027-01-01** | **3286** | **2602 (79%)** |

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/commits-per-repo-dark.svg">
  <img src="docs/dev-stats/commits-per-repo-light.svg" alt="Commits per repo" width="100%">
</picture>

Combined line changes (insertions + deletions across all commits): **989.566**, of which **913.637** landed in AI-co-authored commits.

Commits without an AI co-author line are presumed human-only (manual fixes, merges, config tweaks) — not independently verified.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Hours of development (lower-bound estimate)

Clustering each repo's commit timestamps into working sessions — commits within 2h of each other join the same session, and each session gets a 30-minute lead-in credited ahead of its first commit — gives a combined **1006.4 hours** across all four repos.

| Repo | Hours (session-clustered) |
|---|---|
| gaggiuino-local-profiler | 727.8 |
| glp-integration | 141.1 |
| glp-lovelace-card | 71.0 |
| glp-order-card | 66.6 |
| **Combined** | **1006.4** |

This is a **lower-bound estimate derived from git commit timestamps only**, not measured time — it undercounts real work because a long AI-agentic session (orchestration, agent dispatch, review between infrequent commits) can run for hours between commits.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## AI model breakdown (by commit co-author line)

| Model | Commits |
|---|---|
| DeepSeek V4.1 Flash | 945 |
| Claude Sonnet 5 | 829 |
| Claude Sonnet 4.6 | 355 |
| Claude Opus 5.5 | 165 |
| Claude Opus 5.6 | 79 |
| Claude Opus 5 | 55 |
| Claude Sonnet 5.5 | 53 |
| Claude Opus 4.8 | 47 |
| Claude Fable 5 | 41 |
| Claude (version not recorded) | 12 |
| DeepSeek V4 Flash | 9 |
| Big Pickle | 4 |
| Claude Haiku 4.5 | 4 |
| Claude Fable 5.2 | 2 |
| Claude Haiku 5.5 | 2 |

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/model-breakdown-dark.svg">
  <img src="docs/dev-stats/model-breakdown-light.svg" alt="AI model breakdown by commits" width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/model-timeline-dark.svg">
  <img src="docs/dev-stats/model-timeline-light.svg" alt="AI commits per month by model" width="100%">
</picture>

The exact co-author string varies by era as model names changed over the project's lifetime — this table groups by the literal string used in each commit, so the same underlying model released under a new name shows up as a separate row.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/dev-stats/section-divider-dark.svg">
  <img src="docs/dev-stats/section-divider-light.svg" alt="Section divider" width="100%">
</picture>

## Cost

The maintainer pays a flat **$20/month** for Claude Pro, regardless of usage volume — this is the actual subscription cost, not a token-usage estimate. Counting every calendar month touched since the first commit (2026-05-20), 9 months works out to **$180.00** for every Claude-model commit combined, regardless of which Claude model did the work.

This assumes a continuous subscription for the whole span — it does not account for any gaps where the subscription might have lapsed.

| Model | Commits | Cost |
|---|---|---|
| DeepSeek V4.1 Flash | 945 | not tracked |
| DeepSeek V4 Flash | 9 | not tracked |
| Big Pickle | 4 | not tracked |

These models are billed per API usage, not a flat subscription, so no dollar figure is derivable from git history alone — no commit yet reports its own cost via a `Co-Authored-Cost-Usd` trailer.

DeepSeek API credit topped up so far: **$122.00** (7 top-ups since 2026-09-15). This is prepaid credit, not measured usage, so it is an upper bound for what the DeepSeek commits above cost.

---
*This file is generated. Do not hand-edit — re-run `node scripts/dev-stats.mts` instead.*
