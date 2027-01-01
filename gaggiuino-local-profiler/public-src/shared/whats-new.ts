// In-app "What's New" changelog (#610). Hand-maintained, English-only
// subset of CHANGELOG.md's most recent releases — CHANGELOG.md stays the
// full/source-of-truth history; this is a curated highlight list meant to
// be readable inside the app itself, not generated from CHANGELOG.md's
// Markdown. Add a new entry here by hand whenever a release ships (see
// CLAUDE.md's Commits section). Pure data, no DOM deps.
//
// Highlight text is deliberately English-only, not run through i18n like
// the rest of the UI — historical release notes aren't practical to
// machine-translate, same reasoning as shot annotations/tasting notes
// staying user-authored/English-source. Only the Settings card's own
// title/description are translated.
//
// Keep this list newest-first; getWhatsNewEntries() below re-sorts and
// caps it defensively so an out-of-order manual edit can't silently show
// entries in the wrong order or let the list grow unbounded.
export interface WhatsNewEntry {
    version: string;
    date: string;
    highlights: string[];
}

const WHATS_NEW_ENTRIES: WhatsNewEntry[] = [
    { version: '3.13.0', date: '2027-01-01', highlights: [
        'Happy New Year! GLP now stands for Golden Layer Project. Your data, settings and addresses stay as they are.',
        'See what your coffee costs: energy per shot, day and week for a Gaggiuino with an energy meter.',
        'GLP reminds you with a push notification when maintenance is due.',
        'GaggiMate: firmware updates, daily backups and mode control from Home Assistant.',
        'Any other espresso machine can send its shots to GLP.',
        'Assign frozen portions to any bag and see what is loose and what is frozen.',
        'Faster start, statistics and dial-in with a long history.',
        'Fixed: more reliable bean, dose and profile changes, guided dial-in, shop import and orders.',
        'Thank you for every shot, idea and bug report. May 2027 bring you a golden layer on every cup.',
    ] },
    { version: '3.12.0', date: '2026-12-21', highlights: [
        'Happy holidays: snow, a tree and a little coffee train until January 6. Switch it off under Settings → Appearance.',
        'A Gaggiuino on current firmware is ready when its own warm-up time is over, as on the machine display.',
        'The Live tab shows when the machine is reheating after a flush or still too hot after steaming.',
        'New language: Brazilian Portuguese.',
        'AI assistants can save their analysis to a shot and record its bean and dose.',
        'Fixed: faster shot, library and maintenance pages, clearer error messages, and more reliable dial-in wizards.',
        'Merry Christmas, happy holidays and a good start into 2027! Thank you for all your shots, ideas and bug reports this year. May your puck never channel.',
    ] },
    { version: '3.11.0', date: '2026-12-12', highlights: [
        'Every view and every shot has its own address, and Back closes a dialog first instead of leaving the app.',
        'Compare two shots side by side, and the Live tab follows the machine you select.',
        'Grind advice, freshness and statistics come from one calculation, so every page shows the same numbers.',
        'Ratings chosen offline are saved once you are back online.',
        'Shots under 8 seconds count as aborted, and deleting a machine now deletes its shots after a confirmation.',
        'Fixed: many fixes for several machines, restore, maintenance, phones and screen readers.',
        'Security: built with Go 1.27.5.',
    ] },
    { version: '3.10.0', date: '2026-11-28', highlights: [
        'Help improve the shot score: Settings > Data > Donate shots saves an anonymised file of your rated shots to post in #shot-donations on the GLP Discord. GLP uploads nothing itself.',
        'Grinder scales cover dials that read in parts, such as number and ticks, with ready-made layouts and an example setting in the grinder form.',
        'Rate a shot in two taps right after it ends: stars and a taste tag in the Live tab and on your newest unrated shot.',
        'Choose the home country of the coffee world map in Settings, and dates and times follow your browser region.',
        'Works with the newest Gaggiuino firmware: machine backups work again, Cafe Mode tokens are never stored in a backup or shown in the browser, and a half-finished firmware update is detected and offered again.',
        'Fixed: the power button switches the selected machine, the world map and score trend show the right counts and labels, nothing scrolls sideways on a phone, and a shot without a pump run gets no score.',
    ] },
    { version: '3.9.0', date: '2026-11-24', highlights: [
        'Profiles can have their own target time, and two beans can be compared side by side.',
        'Shots, Live, Orders and the profile editors are laid out like Home Assistant pages, with the verdict or the machine state at the top.',
        'Buttons, chips, badges, menus and dialogs look and work the same on every page, and the shared shot card matches the shot page.',
        "GaggiMate v1.10.0: marking maintenance done resets the machine's counter, and the Live tab shows the machine's state.",
        'Fixed: saving a Gaggiuino profile updates it instead of copying it, and the profile editors open while the machine is off.',
        'Security: updated websocket library for MQTT.',
    ] },
    { version: '3.8.1', date: '2026-11-18', highlights: [
        'Fixed: GaggiMate shot history keeps syncing when one shot cannot be read, the desktop shot list stays open while you pick shots, and aroma and origin changes on a bean are saved right away.',
    ] },
    { version: '3.8.0', date: '2026-11-16', highlights: [
        'Settings is now a grouped list like in Home Assistant, with search and sub-pages.',
        'Tag how a shot tasted (sour, bitter, balanced or thin) and the grind advice takes it into account.',
        'Beans know their roast level and the profiles that worked for them, and grinders get a default and their own grind scale.',
        'The Dial-In and Achievements pages are clearer, and the library saves your changes by itself.',
        'Fixed: achievements with a counter unlock again, bean age is the same everywhere, and GaggiMate scale weights are shown.',
        'Security: built with Go 1.27.4.',
    ] },
    { version: '3.7.0', date: '2026-11-08', highlights: [
        'The maintenance page now shows what is due next, with simple lists for tasks and the log.',
        'Gaggiuino machines keep a history of their settings and profiles that you can compare and restore.',
        'Saved photos can be cropped again at any time.',
        'Saving a new coffee asks for its bag straight away.',
        'Fixed: the backflush and descaling guides are back, and firmware updates show their progress until the machine has finished.',
    ] },
    { version: '3.6.0', date: '2026-11-01', highlights: [
        'Mix beans in one shot: split a dose over up to four beans, each bag deducted by its own grams.',
        'Take photos with a camera inside the app, on every photo field.',
        'Set your own bean freshness windows and low-stock threshold in Settings.',
        'The guest kiosk can use its own orders-only key with a ready-made link.',
    ] },
];

const MAX_ENTRIES = 8;

function compareVersionsDesc(a: WhatsNewEntry, b: WhatsNewEntry): number {
    const pa = a.version.split('.').map(Number);
    const pb = b.version.split('.').map(Number);
    for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
        const diff = (pb[i] || 0) - (pa[i] || 0);
        if (diff !== 0) return diff;
    }
    return 0;
}

// Newest-first, capped at MAX_ENTRIES — callers never need to sort/slice
// themselves.
function getWhatsNewEntries(): WhatsNewEntry[] {
    return [...WHATS_NEW_ENTRIES].sort(compareVersionsDesc).slice(0, MAX_ENTRIES);
}

export { WHATS_NEW_ENTRIES, MAX_ENTRIES, getWhatsNewEntries };
