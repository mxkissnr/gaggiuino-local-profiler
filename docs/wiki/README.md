# Wiki source

These pages are the source of the [GitHub wiki](https://github.com/mxkissnr/gaggiuino-local-profiler/wiki). Change them here, never in the wiki itself: publishing a release overwrites the wiki with this folder (`.github/workflows/wiki-publish.yml`).

- Every page exists twice: `Page.md` in English and `Page-de.md` in German. Always change both.
- Describe what the app does now, in short sentences. What changed in which version belongs in the changelog.
- Say each thing on one page and link to it from the others.
- Put names from the app in bold, exactly as the app shows them in that language. Bold text that ends with `:`, `.` or `?` counts as a lead-in or a sentence, not as a name.
- Link to other pages without `.md`: `[Usage](Usage#notes)`.
- Images are the files in `gaggiuino-local-profiler/docs/screenshots/`, linked as `images/<name>.png`.

`gaggiuino-local-profiler/test/wiki.test.ts` checks links, both languages, names from the app and the app options. This README is not published.
