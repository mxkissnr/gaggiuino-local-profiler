<!-- Base branch: dev (or the feature/* branch named in the issue), not main. See CONTRIBUTING.md. -->

## Summary

<!-- What does this PR change and why? -->

## Related issue

Closes #

## Checklist

- [ ] Issue linked above
- [ ] Changelog fragment added in `gaggiuino-local-profiler/changelog.d/` (user-visible changes only)
- [ ] `DOCS.md` + `DOCS.de.md` updated (if user-facing change)
- [ ] Wiki page in `docs/wiki/` updated in English and German (user-visible changes only), or reason given below
- [ ] `README.md` features table updated (if new feature)
- [ ] Version bumped in all four spots (`config.yaml`, `package.json`, `go/internal/system/version.go`, `go/internal/backup/bundle.go`) if applicable — `config.yaml` is canonical, `test/version-sync.test.ts` enforces the match
- [ ] Release PRs only: acceptance protocol `docs/acceptance/vX.Y.Z.md` added, no failing or pending case

Wiki: <!-- "updated", or "not needed, <reason>". Required when the PR adds a changelog fragment. -->

## AI assistance disclosure

<!-- Required. Tick exactly ONE level and fill in the tools/models line. -->
<!-- The durable record is the `Co-Authored-By:` trailer on each AI-assisted commit;
     this section is the human-readable summary for reviewers. -->

- [ ] **none** — no AI tool involved
- [ ] **assisted** — AI autocomplete or review suggestions only; code written by a human
- [ ] **substantial** — AI generated significant portions; human reviewed and revised
- [ ] **generated** — code is AI-generated end-to-end; human reviewed and takes responsibility

Tools / models used: <!-- e.g. "Claude Code (Sonnet 5.5)", "GitHub Copilot", "none" -->
