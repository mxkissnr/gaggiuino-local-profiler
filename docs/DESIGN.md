# Design language

The app runs inside Home Assistant, so every page follows Home Assistant's interaction patterns. They are built with the app's own tokens, fonts and colours; no Home Assistant or other UI library is added.

## Page anatomy

1. **Verdict first.** One sentence on what is going on, and one big number next to it.
2. **Top app bar only when it carries something.** Back navigation, search or an overflow menu. A main page shows no bare title bar: the active tab and the bottom navigation already name the page (nothing twice). There is no second button row: rarely used actions go into the overflow menu.
3. **Filter chips** sit below the bar and filter the whole page.
4. **Cards group list rows.** A row has an icon or avatar, a title, a subtitle, a value and a chevron, with hairlines between rows. A card may carry a small grey heading with a counter. This replaces card stacks and tile grids. Pictures still come first where they carry information: charts, bean stickers, the machine icon.
5. **One floating action button** for the page's main action, if the page has one.
6. **A click opens details.** A centred dialog on desktop (900 px and wider), a bottom sheet with a handle on phones. The page itself does not grow.
7. **Settings are a grouped list** that leads to sub-pages, like Home Assistant's settings. On desktop the list sits on the left and the open sub-page on the right; on a phone the sub-page replaces the list and has a back arrow. A sub-page is a list of rows with the control on the right: a switch, pills, a dropdown, or a value with a chevron that opens a dialog. The highlight of a row reaches both card edges.
8. **Rarely used things are folded away.** Like "Empty & archive" in the library.

Statistics (#1467), maintenance (#1923) and the coffee library's shelf still follow the earlier style: one sticky toolbar with search and chips, boxless sections under a section title, sticker tiles, and details in a popover next to the target on desktop. Their verdict, folds and two-column desktop layout already match these rules; the rest moves over in a later pass. Until then, a change to those pages keeps their current style rather than mixing the two.

## Rules

- **Nothing twice.** Every number or fact appears once per page. Before adding one, check the verdict, the other sections and the charts.
- **Figures come from the server.** A number the server derives — a shot's average pressure, flow and temperature, its yield, ratio, EY rating, channeling and phase split — is shown as served, never recomputed on the page. The page formats it and picks the colour; the rule that produced it lives in Go.
- **Use space well.** No empty boxes and no half-empty rows or columns. Desktop gets its own two-column layout with balanced columns, never a stretched phone view. Maps and charts zoom to the part that matters.
- **Long periods stay calm.** Past a month or so, the score trend draws one point per calendar day — a 7-day rolling mean with a low/high band and month-first tick labels — and a day opens its own detail. On a phone the coffee year shows 22 weeks at a time, sized to fill the width, and pages back through the year with buttons beside the shown date range; wider screens show the whole year. It has a legend for the heat scale and the crema dot.
- **Love for detail.** Every view gets small coffee touches (a crema dot for a 100, ice for frozen beans, cup streaks, travelling bean routes, fact cards). They respect `prefers-reduced-motion` and are never loud. Easter eggs never appear in release notes, docs or public issues.
- **Mobile is designed, not shrunk.** Design at 390 px first; touch targets are at least 44 px. Nothing scrolls sideways on a phone: button rows, tabs and chips wrap onto the next line, a wide grid pages instead of scrolling, and the bottom navigation is the only way across.
- **One sheet header.** Every bottom sheet and its desktop dialog share the same bar: close on the left, the title, then the main actions as 44 px icons on the right, each with an `aria-label` through `t()`. There is no extra Cancel button; closing is the cancel. A confirmation keeps both answers next to each other (the brew confirmation, a backup export or restore), and its header close does the same as its Back or Cancel answer. The bar stays at the top while the content scrolls and only then draws a hairline. The more menu keeps only what the bar does not already show. The pages that still use popovers (see above) give them the same bar.
- **One visual system.** The role decides the shape (see "Shapes and components"), surface colour instead of borders, `tabular-nums` for numbers, one score colour scale (ok / warn / err), Figtree for text and numbers (titles and big numbers alike), Fraunces only for bean names, warmth through colour rather than typography.
- **Readable.** Contrast of at least 4.5:1, labels included; both light and dark theme.
- **No generic look.** No default font stacks, no purple gradients, no emoji, no interchangeable dashboard cards; every element earns its place with real data.
- **Seven languages.** Every visible string goes through `t()` in all seven language files.

## Shapes and components

The role decides the shape. A page picks a role, never a look.

| Token | Used for |
|---|---|
| `--radius-ctl` (8 px) | everything interactive: filter chips, buttons, inputs, dropdowns, segments, input chips (flavour/origin) |
| `--radius` (10 px) | cards and containers |
| `--radius-lg` (16 px) | bottom sheets and dialogs |
| `--radius-full` | only non-interactive status badges, avatars, dots and progress bars |

Round therefore means "status", not "clickable". Heat map and calendar cells are square.

The shared components live in one block near the top of the stylesheet. A page class keeps only layout (position, grid area, gap), never colour, radius or padding.

Chips, buttons, and the search fields and dropdowns that share a row with chips have one height, `--ctl-height`: 44 px on touch devices (`pointer: coarse`), 36 px with a fine pointer. Input chips with a remove button (flavour, origin, order menu variants) and the aroma chips are `.chip--input`; their page class only sets the tint.

| Role | Class | Variants | Active state |
|---|---|---|---|
| Filter chip, single-choice pills | `.chip` | none | `aria-pressed="true"`: accent tint and accent border; never an `.active` class |
| Button | `.btn` | `.btn--primary` (the one main action of a view), `.btn--tonal` (positive secondary action), `.btn--quiet` (neutral secondary action), `.btn--danger` (destructive); `.btn--icon` makes any of them an icon-only square | none; a control that stays on is a chip |
| Status badge | `.badge` | neutral (no modifier), `.badge--ok`, `.badge--warn`, `.badge--err`, `.badge--info`, `.badge--accent`; the score scale `.badge--score-great`, `.badge--score-good`, `.badge--score-ok`, `.badge--score-low`, `.badge--score-bad`; `.badge--scrim` for a badge on a photo | none; a badge is never clickable, a clickable status is a `.btn` or a `.chip` |
| Input chip | `.chip--input`, on its own, never with `.chip` | the tint through `--input-chip-c` (background, border) and `--input-chip-ink` (text) | none |
| Section title | `.section-title` | optional counter in `.section-title__count` | none |
| Card title | `.card-title` | none | none |
| Overflow menu | `details.lib-sheet-more` > `summary` + `.lib-sheet-menu-list` > `button.lib-sheet-menu-item` | every entry is an icon and its label; `.del` for delete (red, last, after a `.lib-sheet-menu-sep`); the summary is the ⋯ or an icon, or a `.btn` when the trigger needs a label | `open` on the details; one menu open at a time, a pick, a press outside and Escape close it |

Every status label is a `.badge`. A page class next to it only places it (margin, grid area, position); a badge never has a border or its own tint.

Every action button outside the navigation is a `.btn` with exactly one of the four variants, and a view has at most one `.btn--primary`. The icon buttons in a sheet header keep their 44 px size with `--radius-ctl`; top bar tabs and the bottom navigation are not buttons in this sense. Sync and the machine power toggle in the top bar are actions, so they are `.btn--quiet` (the power toggle as `.btn--icon`, coloured by the machine's on/off state).

A card or form names itself with a `.card-title`: a settings card, the result at the end of a wizard. A group inside a card or form is headed by a `.section-title`. A dialog or bottom sheet uses neither for its own title: the title sits in the sheet header bar (`lib-sheet-bar`, the close button first, then `lib-sheet-bar-title`), see "One sheet header". The barcode scanner is the one exception: it is a full-screen camera overlay, not a sheet, so its title is a `.card-title` and its Close button stays below the camera.

The ordering kiosk is the one page with its own controls. It is a separate page for guests at a wall tablet or an e-ink screen and loads only the tokens, not the app stylesheet: its main actions are 56 px tall for a standing user, its drinks are large tiles, a press scales the control instead of a hover, and the e-ink mode redraws every control in black and white with a 3 px border. Colours, spacing, radii and fonts still come from the tokens; `.btn` and `.chip` are not used there.

A guard test fails on any literal radius, literal px padding, `transition: all` or page class named `*-chip`, `*-badge`, `*-pill`, `*-tag` or `*-btn` that sets colour, background, border or radius, and on radius or padding in an inline style that a view or component writes, and on a menu outside the overflow menu pattern: its own `*dropdown*`, `*popover*`, `*popup*` or `*-menu*` class, a menu list outside `details.lib-sheet-more`, a menu entry that is not a button, or a menu entry without an icon (text-only only where the label is the meaning: the GaggiMate stop conditions). Navigation items, menu entries and notification dots are not buttons or badges, so their classes say what they are (`bottom-nav-item`, `lib-sheet-menu-item`, `maint-dot`).

## Interaction rules

The same kind of control behaves the same way on every page.

- **Choosing.** Show a fixed set of up to 5 short options as visible pills. Use a dropdown for longer lists and for anything backed by the library. Use free text with suggestions only where new values are legitimate; never free text for a fixed set and never a native `<datalist>`. A visible choice is faster, and a mistyped value cannot split the data.
- **Saving.** Editing an existing entry saves automatically and shows a visible saved state; creating an entry uses a save button. Nothing is lost on edit, and a new entry only exists once the user decides it should.
- **Confirming.** No native `alert` or `confirm`. Use one dialog for irreversible actions and a toast with undo for everything else. Browser dialogs cannot be styled or translated consistently and block the page.
- **Errors.** Show field errors at the field and everything else as a toast. The user sees the problem where it can be fixed.
- **Popups wait for a usable page.** Achievement and What's New popups open only once a machine has an address, so a fresh install is never covered by one while it is still being set up. Nothing is marked as seen while they wait, so each one still appears once the machine exists.
- **Numbers.** Put the unit in the label, always set min, max and step, and accept a comma as decimal separator. Users type in their own locale, and limits stop impossible values early.
- **Dates.** Format every date through one shared helper with a short and a long form. Views that format on their own drift apart.
- **Switches.** A toggle takes effect immediately; a checkbox belongs in a form with a save button. The control then tells the user whether anything still has to be saved. A plain on/off setting is a switch directly on its settings sub-page, never behind a dialog; a dialog is for values that are saved together. The one exception is the AI assistant dialog: it grants access, so it is saved on purpose.
- **States.** Every view defines its loading, empty and error state. No view is ever blank or stuck without saying why.

## Checklist before a UI pull request

- [ ] Verdict first.
- [ ] No bare title bar; a top app bar only for back, search or overflow; filter chips first if the page filters.
- [ ] Lists are cards of rows (icon, title, subtitle, value, chevron), not card stacks or tile grids.
- [ ] Chips, buttons, badges, section titles and card titles use the shared components only; a dialog's title sits in the sheet header.
- [ ] No number twice.
- [ ] Screenshot at 390 px and at 1280 px attached.
- [ ] Every clickable row opens its details: a dialog on desktop, a bottom sheet on phones, close top left and no extra Cancel.
- [ ] Reduced motion checked.
- [ ] Light and dark theme checked.
- [ ] All seven languages.
- [ ] Interaction rules followed: choosing, saving, confirming, errors, numbers, dates, switches.
- [ ] Loading, empty and error state defined for every view.
- [ ] No native `alert`, `confirm` or `<datalist>`.
