## [Unreleased]

## [3.13.0] - 2027-01-01

### Before you update
- **The new name:** GLP used to stand for Gaggiuino Local Profiler. It now works with more than one kind of machine, so the name changed. You do not have to do anything: your data, settings, entity ids and the repository address stay as they are.
- If GLP runs as a Home Assistant app, downloads that contain passwords and changes to a machine's switch entity now only work when you open GLP through Home Assistant. Docker installations are not affected.
- Update the Home Assistant integration to v1.38.0 as well. It brings the new name and matching values to Home Assistant.

### Added
- **Energy and cost:** for a Gaggiuino with an energy meter, the shot page shows what a brew used and cost, Analytics shows it per day and week, and the Live tab shows the current power draw. Set your electricity price under Settings → Machines.
- **Maintenance reminders:** GLP sends a push notification when a maintenance task is due.
- **GaggiMate:** GLP shows the installed firmware, offers updates and follows their progress. It backs up settings and profiles every day, never with passwords or Wi-Fi data. With machine control switched on, you can restore a backup and change the mode from Home Assistant. Updates, backups and control need firmware v1.9.0 or newer.
- **Other machines:** any espresso machine can send its shots to GLP. Add it as "Other machine"; the guide with an ESP32 example is in the repository.
- **Frozen coffee:** assign frozen portions to any bag, and see on the bean card how much is loose and how much is frozen.
- **MQTT:** encrypted connections (TLS), and the settings show whether GLP is connected or the login was refused.
- The day view of the coffee year steps to the previous and next day.

### Changed
- The app starts with a much smaller download, and statistics and the dial-in page open much faster with a long history.
- "Set up shot" in the Live tab shows your logging defaults and saves them together with what you choose.
- Notifications for machine and library are simple switches that take effect at once.
- The holiday decoration now runs from December 1 to December 31.

### Fixed
- Changing the bean fills in that bean's own grinder, grind and dose.
- Beans with the same name stay separate, two orders never end up on one shot, and milk is taken from the stock only once.
- A note is no longer overwritten by a second device that still shows the old state.
- Saving a Gaggiuino profile keeps all its stop conditions, and so does changing the stop weight of a GaggiMate phase.
- Profile editors and the machine form ask before they close with unsaved changes.
- The guided dial-in gives the same advice as the shot page and finds shots of a second machine.
- "Machine ready" no longer appears right after steaming, and the Live tab shows the water temperature during a shot, like the saved shot.
- "Ready by" uses your machine's warm-up time right after an app restart, and is done once the machine is already on at the planned time, so it no longer switches the machine on again after you switch it off.
- The shop import reads prices in other currencies and sizes such as "1.000 g" correctly.
- Values outside a sensible range are refused with the allowed range at the field.
- Bean photos can be saved on a phone again.
- Many more small fixes across the app.

### Security
- The guest tablet's key can no longer read which devices get notifications.
- Restored settings, guest orders and uploaded images are checked more strictly.

## [3.12.0] - 2026-12-21

### Before you update
- A Gaggiuino on firmware main-12fe499 or newer now counts as ready when its own warm-up time is over, as on the machine display. That can be later than before, also for automations that use the preheat sensors.

### Added
- From December 1 to January 6 the app shows a small holiday decoration with snow, a tree, a snowman, a sleigh full of coffee sacks and a little train. You can switch it off per device under Settings → Appearance.
- Brazilian Portuguese is available as an interface language, and Brazil can be chosen as home country on the coffee world map. Thanks @saulozitos.
- An AI assistant can save its analysis to a shot, shown apart from your own notes. Thanks @ryanrich.
- An AI assistant with write access can record which bean and how much coffee a shot used, so stock, bean age and statistics follow.

### Changed
- A Gaggiuino that reports its own warm-up time counts it down in the Live tab, the Home Assistant sensors and the ready notification, and scheduled warm-ups start that many minutes ahead.
- After a flush the Live tab shows "Reheating …", and "Temperature not stable" while the boiler is too hot after steaming.
- The Profile Dial-In wizard checks a typed value against the limits before sending it to the machine.
- A failed connection test says why: no answer, unknown name, connection refused or an unexpected answer.
- During a Gaggiuino firmware update the app says that a stage is being prepared instead of staying at 0 %.

### Fixed
- The shot page, the library and the maintenance page load faster.
- The dial-in wizards find a new shot even when the machine's clock is behind, and no longer suggest a change in the wrong direction.
- Pre-infusion includes the soak when a profile pauses the pump after filling. Thanks @ryanrich.
- When shots cannot load, the page says what failed and what to do.
- Banners no longer cover the navigation.
- A comparison of two shots has its own address, so reload, shared links and Back work.
- When a machine starts counting its shots from 1 again, GLP says that the sync is paused and offers to import the new shots.
- Bean age, the coffee-year day sheet and the recipe badge show the right numbers.
- A brew ratio of 1:0 no longer lowers the score.

## [3.11.0] - 2026-12-12

### Before you update
- **Shots shorter than 8 seconds now count as aborted: they get no score and no longer count in statistics, so some of your statistics can shift slightly.**
- **Deleting a machine now also deletes its shots, maintenance history, profiles and orders, after a confirmation that says how many there are. Its machine backups are kept.**

### Added
- **Every view and every shot has its own address you can bookmark or reload, and Back closes an open sheet or dialog first, then returns to the previous view instead of leaving the app.**
- **The Live tab follows the machine you select, not only the default one, and after a shot it shows the score and grind verdict above the quick rating, with a button to open the shot.**
- **The welcome dialog offers "Restore backup" for moving to a new install.**
- **The shot page header shows the date and time the shot was pulled, also for today's shots.**

### Changed
- **Comparing two shots shows them side by side, A and B, with the change for recipe, process and result, and says which shot scored higher.**
- **Grind advice, best grind combinations, start grinds, bean freshness, statistics and yields now come from one calculation on the server, so the shot page, Statistics, Dial-In, the library, the share card and the AI assistants all show the same numbers in every language.**
- **A grind comparison stays correct after a grinder zero-point reset, and renaming a grinder keeps its shots, grind settings and burr wear connected.**
- **The bean form shows the everyday fields first and folds rarely used ones under "More details".**
- **Dial-In is easier to read: rows show yield and ratio, the pressure chart has axes and a legend, and the guided dial-in fills in a start grind and dose for the bean and grinder you pick.**
- **With several machines, the top bar shows the machine name once, and log lines name the machine they are about.**
- **The app also recognises the newer Home Assistant ingress header, so it keeps opening from the sidebar after Home Assistant drops the old one.**

### Fixed
- **Score and grind advice: shots in which nothing was extracted get no verdict and do not move the Dial-In wizard, GaggiMate shots that end on their phase time get no advice from their duration, and a shot far off its target no longer shows a green score.**
- **Ratings, taste tags and notes chosen while offline are kept and saved once the connection is back, and a failed save no longer looks saved.**
- **Several machines: a second GaggiMate syncs itself instead of the default one, links to another machine's shot open the right shot, "Last" copies only from the same machine, and shots made after a machine's shot counter was reset are imported again.**
- **Shots from a machine whose clock was not set show "Date unknown" instead of January 1970, and a standalone Docker install uses the time zone from its TZ setting.**
- **A restore keeps this install's MQTT settings unless you choose otherwise, lists every restored section with its count, and the backup dialog no longer closes on Escape while a transfer runs.**
- **Maintenance: one backflush session shows up once, trashed shots no longer count, and shared equipment says "all machines".**
- **An unreachable machine no longer writes a log line every second, and the Live tab no longer shows a target of 0° or flush hints while the machine is in standby.**
- **A fresh install guides you to set up a machine, and popups wait until one is set up; a rate-limited access token no longer makes the app look like a fresh install.**
- **The bean form, machine form and freshness settings mark a wrong or missing value at the field instead of dropping it or doing nothing.**
- **On a phone, top bar buttons are easier to tap, the shot page shows the rating right after the verdict, and labels wrap instead of being cut off.**
- **Screen readers and keyboards: dialogs keep focus and close with Escape, buttons and switches have names, and the app has a main landmark.**
- **Shot page and charts: durations round to the nearest second everywhere, one average pressure is shown, phase labels no longer overlap, and the comparison no longer drops a missing temperature to zero.**
- **Accent-coloured text is readable with every colour scheme, and German texts use "Tag"/"Tage" and "Dunkel".**
- **Many smaller fixes in the library, the shot trash, Statistics and the AI assistant's statistics summary.**

### Security
- **Built with Go 1.27.5 and an updated network library, which close published vulnerabilities in HTTP handling and JSON decoding.**

## [3.10.0] - 2026-11-28

### Added
- **The coffee world map's home country is now a setting under Appearance, the same on every device, with Automatic and None.** Closes #2210
- **Settings > Data can save an anonymised file of your rated shots that you can post on the GLP Discord to help improve the shot score; GLP uploads nothing itself.** Closes #2220
- **Grinder scales now cover dials that read in parts, such as number and ticks (8.2,5 in between), rotation.number.click and number plus letter, with ready-made layouts in the grinder form, and a setting like 8.0 keeps its .0.** Closes #2225
- **Rate a shot in two taps right after it ends, with stars and a taste tag in the Live tab and on the newest unrated shot in the shot list, and donated shots now carry the taste tag.** Closes #2226
### Fixed
- **The coffee world map on the Statistics page now shows only the countries you brewed under the current filter, so its country count always matches the map.** Closes #2200
- **The score trend on the Statistics page shows each date only once, and the time labels of the shot charts no longer overlap on a phone.** Closes #2201
- **With several machines, the power button now switches the machine you have selected instead of always the default one.** Closes #2202
- **On a phone nothing scrolls sideways any more: the shot photo buttons, the library actions and tabs and the achievement filters wrap, and the coffee year shows 22 weeks at a time with buttons to page through the year.** Closes #2214
- **A firmware update that stopped halfway, with the controller and the frontend on different versions, now shows as incomplete in Settings > Machines and is offered again, and a failed update names the step that failed.** Closes #2229
- **Machine backups work again with the newest Gaggiuino firmware (main-7cb0a86), and the visualizer and profiler tokens of the machine and of every Cafe Mode user are never stored in a backup nor shown in the browser.** Closes #2231
- **Dates and times follow your browser's region as well as the app language, so an English interface outside the US shows day-first dates and a 24-hour clock, even when the browser or system names only a language without a country.** Closes #2232, #2238, #2240
- **The grinder scale form now shows only the fields of the chosen scale, keeps the chosen layout visible, names each dial part clearly and shows an example setting.** Closes #2233
- **A shot in which the pump never ran, such as one from a profile without phases, no longer gets a perfect score; it gets no score.** Closes #2242

## [3.9.0] - 2026-11-24

### New
- Profiles can have their own target shot time, so longer or shorter profiles get a fair time score, grind advice and dial-in range.
- Compare two beans side by side: "Compare" in a bean's menu shows results, dial-in, aromas and bag details next to each other.
- With Machine control on, marking backflush or descaling done also resets the counter on a GaggiMate with firmware v1.10.0 or newer, so the machine stops warning about it.
- Settings → About has a Help card with links to the documentation, the Discord community and the form for bug reports and ideas.

### Changed
- The shot page opens with a verdict against your last shot with the same profile and bean. Stars and taste tag are set right on the page, downloads sit in a menu, and the shot list counts the shots of each day.
- The Live tab opens with the machine's state and temperature and shows a running shot's time, readings and phase above a larger chart.
- The Orders page opens with how many orders are waiting and how long the queue will take, and accepts an order with one button that carries the suggested time.
- Both profile editors open with the preview chart and a phase timeline, show only the selected phase's fields and have one save action.
- The shared shot card looks like the shot page: verdict, score and change against the last comparable shot, in your own accent color.
- Buttons, filter chips, status badges, headings and menus look and work the same on every page. Every menu entry has an icon, and Escape closes any open menu.
- Dialogs show their title in one header bar with the close button on the left, and confirmations that delete or overwrite data use a red button.
- Recipes, baskets, puck screens, grinders and library profiles open with a tap, with Delete in their own ⋯ menu.
- Adding a bean ends with one clear choice, save without a bag or save and add a bag. The buttons stay visible while you scroll, and closing with unsaved changes asks first.
- Tapping Bean or Grinder on a shot opens the notes right at that field.

### Fixed
- Saving an existing Gaggiuino profile in the editor updates it again instead of creating a copy, and new profiles keep their phase types and curves.
- Machine profiles are stored locally after one sync, so the editor opens them while the machine is off.
- The GaggiMate profile editor shows whole seconds, and standard profiles with a pressure or flow target show that target and its curve.
- The Live tab shows when a GaggiMate is starting, updating, autotuning or reports an error, instead of "Machine ready".
- GaggiMate's backflush and descaling warnings appear in your language.
- Escape closes the profile editors, and the keyboard stays inside the open editor.
- Shots annotated before this release store the same bean age the shot badge shows, also for frozen portions.
- Screen readers announce which filter is selected and name every phase in the profile editor timeline.
- Confirmation dialogs dim the page behind them fully, so the buttons of an open form no longer shine through.
- The From and To fields in the target time dialog line up.

### Security
- A websocket library used for MQTT is updated to fix the published advisory GO-2026-6278.

## [3.8.1] - 2026-11-18

### Fixed
- GaggiMate shot history keeps syncing when one shot cannot be read from the machine: that shot is skipped and the shots after it import again.
- On desktop, the shot list stays open while you pick shots from it. It only folds when a shot is opened from elsewhere or you collapse it. Thanks @m471j4.
- Adding or removing an aroma or origin while editing a bean is saved right away, and leaving the form no longer asks to discard it.

## [3.8.0] - 2026-11-16

### New
- Tag a shot as sour, bitter, balanced or thin. The grind advice takes it into account, the score stays the same.
- Choose a default grinder in Settings. New shots, bean selection, cloning and guided dial-in use it, with only its own grind settings.
- Grinders can have a stepped or stepless grind scale, and grind input and advice follow it.
- Beans carry a roast level that picks a matching freshness window, with an optional "best for use" range per bean and your own window per roast level in Settings. Thanks @m471j4.
- Each bean lists the profiles that worked for it, lets you pin one as proven, and suggests profiles from similar beans when it is new.
- Shots brewed from a frozen portion show an effective bean age: time in the freezer counts at one twentieth of normal ageing.
- Grinder cleaning counts only that grinder's own shots, and any maintenance task can be paused while its equipment is not in use.
- Optional popups show what an update brought and which achievements you just earned.
- When a bean runs out, GLP offers once to take it off your active list, and only does so if you agree.
- Settings → About lists every open-source library and font the app is built with, with their licences and source links.
- The assistant tools list every origin country of a bean with blend shares, its flavour notes and whether it is decaf.

### Changed
- Settings is now a grouped list like Home Assistant's settings, with search, sub-pages, and forms that open in a dialog or bottom sheet.
- The Dial-In page shows at a glance whether a bean is dialled in and lists its last shots as rows that open the shot's curve.
- The Achievements page shows how many stamps you have and which one is next, switches categories with chips, and lists the stamps that are almost there and the ones you earned last.
- On desktop, the shot list appears only on the Shots page and folds away once you pick a shot, so the chart gets the full width. Sync status, power switch and the Sync button sit in the top bar, and tabs that do not fit move into a "More" menu.
- Dial-In and Achievements no longer repeat their name in a title bar.
- Changes to an existing bean, grinder, basket, puck screen or recipe save by themselves, and the form shows whether each change was saved.
- Grinders and beans are picked from your library everywhere, so a mistyped name can no longer split a grinder's history.
- Questions and errors appear in the app's own dialogs and messages instead of browser pop-ups, and a failed save or delete always tells you.
- Short lists of options are buttons you tap directly, and settings that apply at once use a switch.
- Number fields accept a decimal comma, and the profile editor names the unit of each field.
- Pages say when data is still loading or could not be loaded, instead of looking empty.
- Home Assistant and the debug page now say "app" instead of "add-on".

### Fixed
- Achievements with a progress counter, such as the streak and volume badges, unlock again once earned.
- Bean age is counted the same way everywhere, in whole days of your local time.
- GaggiMate shots weighed with a hardware scale show the measured weight, and the end reasons "hold released" and "target ratio" have a name.
- Shots imported from a Gaggiuino's history keep their profile name. Thanks @zirbio.
- Restoring a backup keeps disabled maintenance tasks disabled, and the restore preview says how many profile changes not yet sent to your machine would be lost.
- A failed orders refresh no longer clears the list or repeats notifications for orders you already saw.
- Library forms tell you when a save fails, and a double tap on Save no longer creates an entry twice.
- A quick double tap on delete no longer asks twice, pasted numbers with a decimal comma are kept, and one rejected preference no longer stops the others from syncing.
- Choice buttons in the bean form and the delete button of a recipe step are named for screen readers.

### Security
- The app is built with Go 1.27.4, which closes a published vulnerability in the standard library that could crash the web server.

## [3.7.0] - 2026-11-08

### New
- Crop saved photos again at any time. GLP keeps the original, and cropping picks up where you left off.
- Gaggiuino machines now keep a history of their settings and profiles. GLP saves one every day, before firmware updates and whenever you ask. You can compare, download and restore any version. Wi-Fi and MQTT passwords are not saved.
- On Home Assistant OS, Home Assistant now finds the app and offers to set up the integration, so you no longer type an address.
- The last shot's curves are available as a picture for dashboards and phone notifications.

### Changed
- The maintenance page is easier to read: what is due next comes first, tasks and the log are simple lists, and tapping a task opens its details.
- Saving a new coffee now asks for its bag straight away, with the roast date filled in.
- Home Assistant stops the app for a few seconds during a backup, so backups always restore cleanly.

### Fixed
- The step-by-step backflush and descaling guides are back, in the details of those two tasks.
- A new coffee no longer shows its only bag as finished.
- A firmware update on a Gaggiuino now shows its progress until the machine has really finished. Keep the machine switched on until then.
- The shop import tells you when a shop blocks it and lets you paste the product data instead.
- Photos: shop photos can be cropped normally, transparent photos get a white background, and cut-out photos no longer get a grey frame.
- Smaller display fixes in the machine backups and on share cards.

### Security
- Updated the system libraries inside the app.

## [3.6.0] - 2026-11-01

### Added
- **The guest kiosk can use its own orders-only key, with a ready-made kiosk link in the Orders settings (copy, or replace the key with «New link»), so a kiosk tablet no longer needs full API access.** Refs #1731
- **Released images now carry a signed build attestation and an SBOM, so you can verify that an image was built by this repository.** Refs #1829
- **Settings now has a bean freshness card where you can set the freshness bands and the grams that count as running low; the freshness badge tooltip shows your own windows.** Refs #1835, #1853
- **Photos can now be taken with a camera inside the app, with a camera button on every photo field next to the gallery pick, so it works in the Home Assistant Companion app too, and photos come out sharp and cropped to what the preview showed.** Refs #1836
- **Bean mix: a shot can now be split over up to four beans, with the grams of each bean set in the annotation sheet and each bag deducted by its own share.** Part of #1837
- **Mixed shots name every bean in the shot list, shot detail, CSV export, share card, Live reference list and the assistant's shot tools, and stay out of per-bean ratings, dial-in progression and grind suggestions.** Part of #1837, #1853
### Changed
- **The automated checks now fail when backend test coverage drops below the level of the last release.** Closes #1560
- **The README and app docs now explain how to install the companion integration from the Home Assistant 2026.11 Marketplace, with HACS remaining the route for older versions.** Refs #1825
### Fixed
- **Shots sync again after the machine's shot history was cleared or its SD card was formatted.** Refs #1824
- **Restoring a JSON backup keeps the shot photos again; only the zip backup restored them before.** Refs #1852

## [3.5.1] - 2026-10-23

### Fixed
- **The reference shot list on the Live page now follows a machine switch right away.** Closes #1759
- **Switching the language now also updates the open shot details and the statistics filter without a reload.** Closes #1760
- **Machine settings answer at once when the machine is switched off instead of waiting for a timeout.** Closes #1762
- **Maintenance entries taken over from the machine now show a translated label instead of English text.** Closes #1763
- **The ratio warning in the shot header now shows a clean scale icon, and the stray dot next to the score is gone.** Closes #1775
- **A bag's roast date can now be corrected after the first shot, and the bean age on a shot follows the corrected date.** Closes #1788

### Security
- **The live-update stream no longer accepts the API token in the address; it uses short-lived tickets only.** Closes #1730
- **The app is built with Go 1.27.3, closing a published certificate-validation vulnerability in the standard library.** Closes #1792

## [3.5.0] - 2026-10-18

### Added
- **Open pages pick up changes made on another device within seconds, without a reload.** Closes #1539
- **New developer MCP tool reports response times, memory and machine traffic of the running app.** Closes #1568
- **The shot list API accepts an optional limit and reports how many shots were pulled today.** Refs #1616
- **A backflush or descale recorded by your Gaggiuino now ticks off the matching maintenance task automatically.** Closes #1639

### Changed
- **The profile list's sync status and the app settings now update on other open pages too.** Closes #1539
- **Pages and the Home Assistant integration load much faster on small devices with a long shot history.** Refs #1616
- **Theme colours and overlay stacking now come from shared tokens, keeping the light theme consistent.** Refs #1618
- **The app starts faster on SD cards because it only fixes data folder ownership when it is actually wrong.** Refs #1621
- **Shot scores now use the same five-step colour scale everywhere, including the sidebar and the analytics tables.** Refs #1622
- **A machine with an invalid address no longer falls back to a built-in placeholder address.**
- **Achievements load faster on devices with a long shot history.** Refs #1721

### Fixed
- **Shots that never reach 5 bar now get a score instead of none.** Closes #1538
- **Screen readers now announce every form field by its caption, and clicking a caption focuses its field.** Closes #1547
- **The bean sheet and shelf now show the same remaining amount as the stock line.** Closes #1553
- **Profile and firmware views open instantly when the machine is switched off, also at its smart plug, instead of waiting several seconds.** Closes #1572
- **An imported bean's photo and map position now appear right away instead of after a later reload.** Closes #1580
- **A machine stuck in a brew or steam mode, or reporting a garbage shot number, can no longer slow the app down or flood the sync.** Refs #1601
- **Odd data from a machine or the MQTT broker can no longer break the live view or grow the app's memory.** Closes #1601
- **Large backups with many photos and backups protected by a passphrase with umlauts can be restored again.** Refs #1602
- **A restore now tells you when photos from the backup could not be written** instead of reporting them as restored. Refs #1602
- **The JSON backup export no longer includes photos that nothing refers to any more.** Closes #1602
- **Restoring a backup no longer brings back invalid shot notes or fails on duplicate entries.** Refs #1603
- **Restoring a backup with a damaged order menu no longer breaks the Orders view and the order cards.** Refs #1603
- **Restoring a backup now checks coffee bags and milk icons like the editor does.** Refs #1603
- **Shot notes survive a machine sync, and the restore preview only counts machines it will really restore.** Closes #1603
- **MQTT now connects once the broker comes online, even if it was down when the app started.** Closes #1604
- **With several machines, a change sent for a machine that does not exist is now rejected instead of being applied to the default machine.** Refs #1605
- **With several machines, the status display stays on the selected machine, and maintenance log entries made in the all-machines view go to the default machine.**
- **With several machines, profile edits and profile dial-in always go to the machine they were started on, even if you switch machines in between.** Closes #1605
- **Editing, freezing and reordering bean bags now always act on the bag you are actually using, also after a bag has been emptied.** Refs #1606
- **Saving a bean no longer overwrites the current bag's roast date, and bag deletes, frozen portions and bag dragging behave reliably.** Closes #1606
- **Placing an order while another one is being completed no longer brings the completed order back or deducts its milk twice.** Closes #1607
- **Back-dated maintenance entries keep their date, and changing two maintenance tasks at once no longer loses one change.** Closes #1608
- **A deleted shot can no longer come back with the next sync, and a shot restored from the trash is never purged by mistake.** Refs #1609
- **An offline profile edit is no longer overwritten by the machine's copy during sync.** Closes #1609
- **A garbled profile list from the machine no longer wipes the locally synced profiles.** Refs #1610
- **A ready-by time that passed while the app was offline no longer switches the machine on later.** Closes #1611
- **Restarting the app no longer cuts off running requests, open tabs no longer miss a refresh, and an empty token file no longer locks the app.** Refs #1612
- **Live updates come back on their own after a dropped network connection.** Closes #1612
- **The reference shot is picked at brew start and your pre-shot setup is saved onto the new shot again, also with live push updates.** Closes #1613
- **Saving a notification setting can no longer reopen the coffee shop when the settings fail to load, and failed saves now show an error.** Refs #1614
- **A save or order action that the server rejects now shows an error instead of looking successful.** Refs #1614
- **Background refreshes no longer erase what you are typing in the dial-in wizards, the orders view or the shot notes.**
- **Background refreshes no longer cut the shot list short, late answers no longer overwrite newer ones in the machine and backup dialogs, and a double tap on Save no longer creates a bean twice.** Closes #1614
- **The app now starts even when the browser blocks local storage.** Refs #1615
- **Photos are handled more safely: a damaged image can no longer crash the app on 32-bit devices, location data is removed even when a photo cannot be resized, thumbnails always match the latest photo, and an imported bean picture never replaces your own photo.** Closes #1617
- **Text and controls that were hard to read in the light theme are readable again.** Refs #1618
- **Form fields are now announced correctly by screen readers, and the order kiosk can be zoomed.** Refs #1619
- **Ratings, cards, dialogs and sheets can now be used with the keyboard alone.** Refs #1619
- **Text fields with umlauts or other non-ASCII characters now get their full length limit, and the backup description no longer contradicts itself.** Refs #1620
- **Input placeholders and the onboarding hint now follow the selected language.** Refs #1620
- **The connection status texts now follow the selected language.** Refs #1620
- **The share card now uses your language, your local date and the machine's own shot number.** Refs #1620
- **More screens now follow the selected language instead of showing German or English text.** Refs #1620
- **The degassing tracker and bean age now also work for roast dates stored as YYYY-MM-DD or typed with a two-digit year.** Refs #1622
- **The assistant tools now report the same current bag, roast date and frozen portions as the app.** Refs #1622
- **The shot share card and the shot details now show the same yield, ratio and preinfusion time.** Refs #1622
- **Imported flavour notes that start with an umlaut are capitalised correctly.** Refs #1622
- **The API description and setup docs now match how the app actually behaves.** Refs #1623
- **Shot notes can be edited again even when an older entry contains a value that is no longer accepted, and comparisons with the previous shot also work for shots taken at the same second.**
- **Bean origins that could not be located during a temporary map-service outage are looked up again later instead of staying missing.**
- **Badges now unlock right after the change that earns them, including rating edits and photo uploads.**
- **Dates entered or shown shortly after midnight no longer jump to the previous day, and a grind setting of 0 is kept.**
- **Moving the open shot to the trash now opens a neighbouring shot instead of the oldest one, recipe averages ignore unrated shots, and exporting a shot with a numeric grind setting works again.**
- **Bean ratings, frozen-portion choices and the bean rankings in Analytics stay with the right bean after it is renamed.**
- **The offline copy of the app no longer keeps error pages, German flavor names like "geröstete Mandel" are recognised, dial-in suggestions show clean values, and a failed tap in the sticker editor keeps your earlier edits.** Closes #1625
- **The "bean running low" and "machine ready" push notifications work again.** Closes #1671
- **Shots are no longer marked down for brief temperature-sensor dropouts that read 0 °C.** Closes #1688
- **Moving a shot to the trash from the sidebar can now be undone right away.** Refs #1716
- **Achievement day streaks now follow your local day instead of UTC.** Refs #1727
- **The container image now declares the correct license.** Refs #1727
- **Several people using the app through Home Assistant no longer share one request limit.** Refs #1732
- **The streak figures next to the coffee-year calendar are no longer cut off when the window is medium-wide.** Refs #1741
- **Screen readers announce the shot list button and the machine status icon in the selected language.**
- **Saving a bean that the server rejects now shows an error instead of doing nothing.**

### Security
- **The app now closes stalled connections and can no longer crash or lose its rate limit through a bad rate-limit setting.** Refs #1601
- **Restoring a crafted backup file can no longer exhaust the app's memory.** Refs #1601
- **Several low-severity hardening fixes: safer exports, links, logs and live-update connections.** Refs #1626
- **Stored photo file types are now checked before photo files are moved or deleted.** Refs #1747
- **Order notifications only ever call Home Assistant notify services, and restored order and menu ids are checked.** Refs #1747
- **Profile actions on a Gaggiuino machine reject profile ids that are not numbers.** Refs #1747
- **Saved MQTT credentials are only reused for the same broker, and a restored API token must have the expected format.** Refs #1747
- **Shot images and machine histories with implausible values no longer slow the app down or exhaust its memory.** Refs #1747
- **The network guard for imports and shop images now also blocks reserved, multicast and IPv4-embedding IPv6 addresses.** Refs #1747
- **Ids are URL-encoded wherever the app builds an API request path.** Refs #1747
- **Requests are only treated as Home Assistant Ingress requests when they really are.** Refs #1747

## [3.4.0] - 2026-10-09

> **Before you update:** the app now refuses requests for unknown host names. Through the Home Assistant sidebar, by IP address or under a local name such as `.local` or `.fritz.box` nothing changes. If you open GLP under your own domain, for example through a reverse proxy, add that domain to the new `allowed_hosts` option right after updating, otherwise that address stops working.

### Added
- **The coffee library is one shelf: beans you are drinking stay on top, your stock stands as bag photos with a stock bar and bag stacks, empty or archived beans tidy themselves away, and the shelf can switch to a compact list.** Part of #1329, #1330
- **Find beans faster: search, filter and sort the shelf, and add a photo right when you create a bean.** Closes #1329
- **Tapping a bean opens a detail sheet with its stock, bags and every action, and beans are archived and restored instead of hidden.** (#1330)
- **Frozen beans hang icicles under their bag on the shelf, and the open label no longer covers the bag photo.** Part of #1350
- **Bean photos can be cut out as stickers right in the bean form, on your own device, and stand on the shelf without a background.** Closes #1336
- **A sticker editor lets you touch up the cut-out with tap and brush, and pinch to zoom for the fine edges on a phone.** Part of #1336
- **The sticker cut-out downloads its models (about 60 MB) once, the first time you use it, so updates are about 60 MB smaller; nothing leaves your network.** Closes #1404
- **The sticker cut-out shows a progress bar with the current step, so it is clear how long the first cut-out still takes.** (#1358)
- **View, filter and sort choices now follow you across devices.** (#1375)
- **Reorder opens the shop page a bean was imported from.** (#1373)
- **Flush a GaggiMate machine on firmware v1.9.0 or newer from the Live view and answer its brew confirmation in GLP, once machine control is turned on in Settings.** Closes #1324
- **GaggiMate shots now sync the moment the machine saves them and show their recorded phases and why the shot ended, and the Live tab shows the machine's own warnings and a firmware update hint.** Closes #1409
- **Achievements have a new "Moments" stamp card and three more endurance stamps.** Closes #1466
- **Statistics now tell you a few surprising facts about your own coffee habits, a tap away from the details.** Part of #1467
- **The app's options in Home Assistant now have readable names and short explanations in all six languages.** Closes #1495
- **Statistics section counters now name the selected period and the verdict says which machine or machines the numbers cover.** Closes #1496
- **Barcode scanning now works on iPhone and iPad, and a barcode can also be typed in by hand.** Closes #1500
### Changed
- **The app now says App instead of Add-on, matching Home Assistant.** Closes #1423. Part of #1407
- **GaggiMate is no longer labelled experimental.** Closes #1423. Part of #1407
- **On a phone a bean closes with a swipe down, and the flavor wheel grows out of the small wheel to full screen instead of opening behind the bean.** (#1374)
- **The flavor wheel now sits right in a bean's details, and the large wheel opens on the full overview with readable labels and a legend.** (#1350)
- **Adding or editing a bean now happens in the same sheet as its details, with the photo on top and Save always in reach.** (#1349)
- **Shop product photos on a plain or transparent background are cut out much more cleanly, because the bag is found first and only that part goes to the models.** Closes #1348
- **Bean photos are cropped in the bag's 3:4 shape, and cut-out stickers keep it, so tall bags are no longer clipped.** Closes #1346
- **Calmer interface: flat accent colors, theme-aware badges and activity colors, and a proper milk icon instead of a fallback emoji.** Closes #1328
- **When another machine than the default is selected, the Live tab offers to make it the default instead of showing the default machine's readings.** Closes #1449
- **The topbar shows the name you gave your Gaggiuino in its own settings, falling back to the name in GLP and then the hostname.** Closes #1454
- **The sticker cut-out is easier on a phone: it fills the screen, you choose Keep or Remove, tap for a smart selection or drag to paint, and removed parts show in red.** Closes #1461
- **Statistics show your coffee year: a day grid with streaks, perfect-shot days and a tap for each day's shots.** Part of #1467
- **Statistics: the score trend uses the score colours, a monotone curve and a click-point popover, and your recipe on average.** Part of #1467
- **The coffee map frames only your origins instead of the whole globe, shows routes to your cup, whole-number shot counts, the zoom hint on one line and each country's beans with a tap.** Part of #1467
- **Statistics show your beans as one shelf by score — only complete rows, photos included — with each bean's details a tap away.** Part of #1467
- **Statistics open with a one-line verdict, and one sticky toolbar filters the whole page by period, bean or profile.** Part of #1467
- **Statistics read like the coffee library now: open sections, two columns on wide screens and the rarer charts folded away.** Part of #1467
- **Sheets have a clear header bar like Home Assistant: close on the left, the name, the main actions as icons on the right.** Closes #1489
- **On phones the statistics stay readable with long periods: a calm score trend and a coffee year with a legend.** Closes #1490
- **On narrower desktop windows the top bar fades out at the edge where more tabs are hidden, and the active tab scrolls into view.** Closes #1516
### Removed
- **Statistics no longer show a separate month calendar; the activity calendar already shows every day.** Part of #1467
### Fixed
- **The off-centre photo in the large flavor wheel is centred again.** Closes #1381
- **A machine whose reachability is unknown now shows as off instead of on.** Part of #1383
- **The machine icon no longer shows a strip of color while the machine is switched off.** Closes #1383
- **The sticker cut-out explains when its tools could not be downloaded and no longer spins forever when the browser stops the cut-out.** (#1404, #1399)
- **The sticker cut-out no longer gives up on a slow first download that is still making progress, and a full disk is reported as a storage problem.** Part of #1404
- **The sticker cut-out now works in the installed app, not just in the development preview.** Closes #1354
- **Cutting out a sticker no longer freezes the app or runs the browser out of memory, and closing the editor gives the memory back straight away.** Closes #1347
- **Restoring a backup no longer pushes leftover profile edits to a machine that now has a different address.** Closes #1406
- **View, filter and sort choices made shortly before closing the app or while offline are no longer lost, and one invalid setting can no longer stop syncing.** Closes #1403
- **A slow GaggiMate no longer ends up with duplicate profiles after a profile save timed out.** Closes #1405
- **Creating a profile whose name matches a different profile already on the machine no longer risks overwriting it.** Part of #1405
- **Saving a new bean with "Save and add bag" opens the bag form again.**
- **Bean age and the degassing hint now also work for roast dates entered in ISO format.**
- **Shots from GaggiMate firmware v1.9.0 are imported with correct curves again.** Closes #1397
- **A remembered machine that no longer exists no longer hides the shot history.** (#1323)
- **Saving a profile to a GaggiMate that silently stops answering now falls back to saving it locally after a few seconds instead of hanging.** (#1319)
- **The bean sheet and flavor wheel fit the window on desktop: the header stays visible, the large wheel no longer overflows, the form uses the extra width, and the small wheel marks the bean's notes.** (#1372)
- **The bean stock line no longer shows the gram unit twice, and the shelf sort by roast date now reads naturally in German.** (#1373)
- **Tapping inside an open bean sheet no longer jumps it back to the top, and the slide-in now plays only when the sheet opens.** Part of #1330
- **A replaced bean, grinder, basket, puck screen or shot photo now shows up right away in every app instead of the old one lingering for up to a day, also for photos the browser cached earlier.** Closes #1357
- **Milk stock and frozen-portion counts now follow corrections to a shot: changing or clearing its drink, milk or frozen portion books the earlier amount back.** Closes #1411
- **Text typed into an open bag, freeze or stock form in a bean's detail sheet now stays when the sheet refreshes, for example after switching language or machine.** Closes #1412
- **A GaggiMate default machine shows its own live readings and live brews when the MQTT live-data transport is selected.** Closes #1447
- **Opening a bean in the library slides in its detail sheet without fading the whole screen.** Closes #1452
- **The shot annotation only asks which milk was used when the chosen drink contains milk.** Closes #1453
- **A shot keeps its saved milk annotation when its drink is not in the loaded drink menu, instead of clearing it.** Closes #1453
- **A shot annotated with a milk but no drink keeps that milk when the annotation panel is opened, instead of clearing it on the next autosave.** Closes #1453
- **Tapping on a phone no longer flashes a blue box around buttons and bean tiles.** Closes #1458
- **The library's List button shows its full outline when active, and shelf text lines up next to frozen beans.** Closes #1460
- **The Keep/Remove switch in the sticker editor shows a cleanly filled button again.** Closes #1469
- **Tapping in the sticker editor works again after zooming with two fingers.** Closes #1472
- **The Go server's test suite no longer fails intermittently while cleaning up after itself.** Closes #1477
- **Opening a bean in the library no longer stops halfway with an error.** Closes #1479
- **Opening the flavour wheel from a bean no longer flashes the whole screen on phones.** Closes #1482
- **Sheets on phones slide in and out smoothly and follow your finger when you drag them down.** Closes #1488
- **The achievements page on the demo site shows its badges again.** Closes #1497
- **A GaggiMate in standby now shows as standby instead of counting down to "ready" with a cold boiler.** Closes #1498
- **A GaggiMate waking from standby starts a fresh preheat, and standby clears when the machine is unreachable.** Part of #1498
- **The GaggiMate profile editor's buttons now follow the app language, and browsers no longer mistake the page for German.** Closes #1499
- **Settings is now a gear icon in the desktop top bar and is no longer cut off on narrower windows.** Closes #1514
- **Backups no longer carry leftover images that belong to no entry, and such files are cleaned up on start.** Closes #1525
- **Restoring a backup no longer fails when it contains a rating for a shot that is not in the backup; that rating is skipped.** Closes #1526
- **The Save button at the top of the bean sheet shows its label again.** Closes #1531
- **The barcode scanner now says when the camera is blocked by a missing HTTPS connection or a denied permission instead of a generic error, and can read a barcode from a photo when the live camera is unavailable.** Closes #1536
- **Adding the first bag to a new bean no longer leaves an empty extra bag behind, and the bag keeps the roast date entered for the bean.** Closes #1540
- **The Live status shows standby, warming up and flushing instead of Ready, and the display on the machine picture shows the current temperature.** Closes #1541
- **Orders placed on the kiosk page keep the chosen milk or bean, so completing them books the stock again.** Closes #1542
- **Smaller fixes in statistics, the flavour wheel, the bean form and the Live preheat countdown, and close buttons labelled in every language.** Closes #1543
- **The preheat countdown now starts when you switch the default machine to one that is off and then turn it on, instead of staying at the full window.** Closes #1551
### Security
- **Tighter limits on machine responses and the page security policy.** Closes #1408
- **Requests for unknown host names are refused.** The app answers when it is reached by IP address, `localhost`, its Home Assistant hostname or a local network name (such as `.local`, `.lan`, `.home.arpa` or `.fritz.box`). If you reach it under your own domain, for example through a reverse proxy, add that domain to the new `allowed_hosts` setting after updating. Closes #1430
- **The MQTT broker password is no longer sent to the browser.** Settings show that a password is set instead. Closes #1431
- **The MQTT settings form no longer pre-fills the broker password.** Leave the field blank to reuse the password found with Home Assistant. Closes #1431
- **The app is built with Go 1.27.2 and an updated HTTP/2 library, closing several published denial-of-service vulnerabilities in the web server.** Closes #1549

## [3.3.0] – 2026-10-02
### Added
- **The coffee library view is now fully type-checked.**
- **Beans can now hold several bags at once as a queue, with a drag-reorderable upcoming list and per-bag stock.** (thanks @Paul-Lukas, #1122)
- **Machine profiles can now be created, edited and deleted while the machine is unreachable, and are pushed to it automatically once it is reachable again.** Part of #1125 Thanks @Paul-Lukas (#1119).
- **The live view has a shot setup panel: pick bean, dose, grinder, grind setting, basket, puck screen and recipe before you pull, and they are saved to the shot automatically.** Part of #1125 Thanks @Paul-Lukas.
- **A browser demo with sample data now runs on GitHub Pages, including a simulated live shot.** Closes #1193
- **AI assistants such as Claude can now read your shots, beans and analytics through an optional built-in MCP server, which is now switched on in the app's Settings page, with developer tools available only on the dev channel.** Part of #1288 Closes #1196
### Fixed
- **GaggiMate machines on firmware v1.9.0 show the profile name, steaming, scale weight and live readings again.** Closes #1303
- **The "First Profile" and "Tinkerer" achievements unlock again when you create or edit a brew profile.** Part of #1286
- **The "Backup" and "Restocked" achievements unlock again when you export a backup or add a bag to an empty bean.** Part of #1286
- **Editing a shot no longer wipes its order attribution, rating or notes when only some fields are saved.** Part of #1273
- **Settings → What's New shows v3.2.0 again, and a release without a What's New entry now fails the tests.** Closes #1240
- **The bean picker now shows a bean as empty based on the stock the server calculated, not only the shots loaded in the browser.** Closes #1225
- **The machine icon in the top bar now shows whether the selected machine is on, not the default machine's state.** Part of #1201
- **With several machines, each one now shows its own reachability, last error and firmware version, and a shot is stamped with the firmware of the machine that pulled it.** Part of #1201
- **Tapping complete twice on an order (or an automation and the dashboard at the same moment) no longer deducts the milk twice.** Closes #1199
- **Backups now also keep the water-sensor setting, the default shot values and your unlocked badges with their original dates.** Closes #1197
- **Library changes made at the same moment (for example a milk deduction from a completed order while you edit a bean) no longer overwrite each other.** Part of #1199
- **Order, dial-in wizard and machine settings screens escape every machine and server value they display.** Part of #1104
- **The bean-age hint and the shot list's translated labels now escape every value they display.** Part of #1104
- **The same no-lost-updates fix now covers every library endpoint — bags, frozen portions, milk stock, grinder resets and image uploads can no longer overwrite a concurrent change.** Part of #1199
- **Adding a new bean, grinder, basket, puck screen, milk or recipe at the same moment as another library change no longer discards either one.** Part of #1199
- **Completing an order no longer attaches it to an older, unrelated shot when no new shot was pulled for it.** Part of #1197
- **The newest shot is no longer skipped for good when the machine reports it a moment before it can be read.** Part of #1197
- **Shot scores in the list, share card and API now use the bean's own target temperature and ratio, like the badges already did.** Closes #1198
- **A firmware update recorded in the maintenance log now shows which version was replaced by which and the shot count at the time.** Closes #1172
- **The screenshot tool now renders in English regardless of the host locale, and a backup restored into its throwaway instance keeps its photos instead of serving blank ones.** Closes #1184
- **The Orders and Live screenshots now keep the seeded demo data when the screenshot tool restores a real backup, and a restore reports how many photos it wrote.** Closes #1185

### Security
- **The generated API token file is now readable only by the app itself.** Closes #1057
- **A machine's last error in the status API is now only sent to authenticated callers, like the existing machine error field, so an anonymous request can no longer see a machine's address.** Part of #1201
- **Values read from a GaggiMate machine are now escaped in the profile editor.** Part of #1115
- **The library sub-views and both profile editors now build their markup through the type-checked HTML builder, so library and machine values can no longer be injected as markup.** Part of #1104
- **The coffee library's bean list and the shot annotation panel now build their markup through the type-checked HTML builder, so every bean, bag and annotation value they display is escaped.** Part of #1104

### Changed
- **The old kiosk address (`/ui/kiosk`) now redirects to the rebuilt kiosk page, so existing tablet bookmarks keep working.** Part of #1267
- **The ordering kiosk now uses the app's look and languages, follows light/dark mode, and has an e-ink mode via `?eink=1`** — reachable at `kiosk.html`, while the old `/ui/kiosk` address keeps working for now. Part of #1267
- **The API description now documents every response the app uses, checked by tests against the real server.**
- **The API description now distinguishes the MQTT settings request body from its redacted response, and marks the machine and order fields that are actually optional.** Part of #1103
- **The analytics screens now build their markup through the type-checked HTML builder, so every bean, grinder, profile and machine name they display is escaped.** Part of #1104
- **The machine settings, status and setup-wizard modules no longer import each other in a circle, with no behavior change.** Part of #1102
- **The unused shot-import progress tracking and its progress bar have been removed from the frontend, with no behavior change.** Part of #1200
- **The whole frontend, including the remaining views and the whole test suite, is now type-checked with the stricter indexed-access rule enabled project-wide.** Part of #1105
- **The library import, dial-in wizard, flavor matching, shot utilities, maintenance, grinder, machine-settings and recipe modules are now type-checked under the stricter indexed-access rule.** Part of #1105
- **The coffee library's basket and puck-screen collections are now typed with the real API shapes.** Part of #1105
- **The frontend's entry point is now linted with the same strict type-checked rules as every other TypeScript file.** Part of #1115
- **The live view is now type-checked.**
- **The screenshot tool can restore a real GLP backup instead of the demo seed, so the README/wiki views can be captured from actual data.** Closes #1181
- **The README now shows the GLP ecosystem and the app's internals as diagrams, and GaggiMate is documented as fully supported.** Closes #1176
- **The app architecture diagram now shows the importer and backup/restore paths through the REST API.** Part of #1176
- **The README's architecture diagrams are now coloured and readable, and the README's AI note credits DeepSeek alongside Claude.** Closes #1180
- **The README's architecture diagrams are now grouped into named areas and toned for readability in both GitHub themes.** Part of #1180

### Removed
- **Removed the old server-rendered fallback pages under `/ui/` (left over from the Go migration); the app itself and the kiosk are unaffected, and `/ui/kiosk` still redirects to the kiosk.** Part of #1200

## [3.2.0] – 2026-09-26
### Added
- **Added a kiosk page for a tablet on the table: guests enter their name, pick a drink and place an order, and see the live queue with estimated times.** Part of #1125
- **Machine profiles can now be duplicated.** Part of #1125
- **Grinders can now log a zero-point history, so re-zeroing a grinder after cleaning no longer means rewriting past shots' grind settings — grind-setting suggestions and comparisons correct for the drift automatically.** Part of #1125
- **Added custom maintenance tasks** — track your own reminders (a name plus an optional shots and/or days interval) next to the five built-in ones, rename or delete them, and disable any task without deleting it. Part of #1125
- **A machine firmware update triggered from the app is now recorded in the maintenance log.** Part of #1136
- **Added the TypeScript toolchain and a blocking type-check gate in CI, the first step of migrating the frontend to TypeScript.** Closes #1106

### Changed
- **Converted most of the frontend's test suite to TypeScript**, typing fixtures and mocks under the strict compiler settings; the tests for the three largest views follow with those views. Part of #1133
- **Converted the frontend's remaining standalone helper modules (image URLs, flavor data and matching, dial-in suggestions, machine icons, score and theme helpers) to TypeScript**, replacing their temporary type stubs with real types. Part of #1126
- **Converted most of the frontend's page-level view modules to TypeScript**, adding types for their DOM handling, state, and chart configuration; the three largest views follow once the open contributor changes to them have landed. Part of #1115
- **Converted most of the frontend's UI component modules to TypeScript**, adding types for their props, state, and DOM handling. Part of #1113
- **Replaced the frontend's 136 scattered, untyped API call sites with a typed, generated-from-OpenAPI client**, consolidating URL-building and machine-ID handling that used to be duplicated per call site into one module per backend area. Closes #1110
- **Converted the frontend's core utility, config, translation, and state modules to TypeScript**, including a typed application-state object and dedicated chart/timer-lifecycle registries. Closes #1108
- **`DEVELOPMENT.md`'s AI model breakdown now recognizes every AI co-author, not just Claude**, and separates Max's flat-rate Claude Pro subscription cost from usage-billed models like DeepSeek instead of implying a single subscription covers all of them. Closes #1100

### Fixed
- **An unusually large machine uptime value no longer risks being read as a different, wrapped-around number.** Closes #1169
- **A shot moved over from the first machine now takes its photo with it.** Part of #1162
- **A Gaggiuino set as the default machine other than the first one now stores its shots under itself, and shots it previously filed under the first machine are moved over.** Closes #1162
- **New shots now appear right after the app starts or the machine is switched on, instead of after the next sync interval.** Closes #1153
- **Orders created via the API keep their milk amount when it is sent as text.** Closes #1154
- **One unusual GaggiMate profile no longer hides the whole profile list.** Closes #1155
- **Shots from additional (non-default) machines are imported again by the scheduled and manual sync.** Closes #1146
- **GaggiMate machines set as the default no longer sync against the first machine's history, so their shots import again under their own machine.** Closes #1147
- **Shots removed by the automatic 30-day trash cleanup no longer come back with the next sync.** Closes #1159
- **Restoring a shot from the trash no longer shows an empty rating and notes, and the trashed latest shot is no longer downloaded again on every sync.** Closes #1150
- **One damaged shot on the machine no longer stops all newer shots from being imported.** Closes #1151
- **Shots in the trash are now deleted automatically after 30 days again.** Closes #1152
- **Water level and uptime now show correctly on current Gaggiuino firmware that reports its status as a list of text values.** Closes #1149
- **Permanently deleting a demo shot or a second machine's shot no longer stops new shots from being imported.** Closes #1148
- **Shot sync works again with firmware that reports shot IDs as text instead of numbers.** Closes #1142
- **Fixed the bottom navigation covering the end of page content.** Part of #1125

## [3.1.0] – 2026-09-17
### Added
- **Gaggiuino machines can now check for, trigger, and track firmware updates directly from the web app**, with a status badge right on the machine's own row in the machines list (installed/latest version, no click needed to see whether an update is available) that expands into a trigger button and progress bar, plus a release-channel (stable/test/debug) selector in the machine's edit form. Both were already fully working on the backend but had no UI before. Closes #1044, #1046

### Changed
- **The AppArmor profile's header now records that the profile was validated in complain mode on real hardware with zero denials**, instead of claiming that validation is still owed. Closes #1083
- **Corrected the AppArmor profile's header, which told reviewers not to ship the profile at enforce although it has shipped at enforce since before 3.0.0**, and made it state what is actually unverified instead. Closes #1055
- **The frontend is now bundled from Go with esbuild's own API instead of a Node/Vite Docker stage**, so the image and CI are Node-free and cold builds skip `npm ci`. Closes #1033
- **Documentation cleanup: "app" terminology to match Home Assistant's add-on rename, a shorter armv7 note, a tidier README screenshot grid and a description of the machine valve fields.** Closes #1039
- **Consolidated several duplicated HTML-escaping helpers scattered across the web app onto a single shared one**, so machine names, "what's new" entries, world-map tooltips and other user-supplied text are all sanitized the same consistent way before being rendered. Closes #1053
- **The Docker build's Go toolchain base image is now pinned to a digest**, matching the other build stages, for a reproducible supply chain. Closes #1063
- **The machine WebSocket connection now runs on the actively maintained fork of its client library**, since the previous one was deprecated upstream with maintenance moved elsewhere. Closes #1058
- **Corrected a Dockerfile comment that wrongly claimed the Go builder stage "builds nothing that ships"**, when it actually compiles the exact server binary the runtime image ships. Closes #1052
- **Issues referenced by a PR merged into the `dev` branch are now closed automatically**, matching GitHub's own behavior for merges into `main`. Closes #1087

### Fixed
- **Manual shot sync and the machine debug probe now route their network calls through the same protection every other machine request already used**, so a machine host that changes what it points to after being saved — or that answers with a redirect — can no longer make the app reach an address it was never meant to. Closes #1049
- **The developer-only debug endpoints are now genuinely absent from release builds.** Three of them were gated on a setting that nothing in the shipped image ever applied, so they existed on every installation despite being documented as development-only. Closes #1051
- **The machine firmware check no longer breaks when GitHub is unreachable.** A rate-limited or timed-out latest-release lookup now returns the installed firmware version with `latest: null` instead of failing the whole request, serves the last known result while the failure lasts, and runs on its own timeout independent of the caller — so Home Assistant's machine firmware entity stops showing "Unknown". Closes #1037
- **The machine firmware update entity now actually detects available updates.** The GitHub latest-release lookup was cancelling its own network request before finishing reading the response, so it never found a match and silently reported "up to date" every single time; a genuine no-match result is also no longer cached as good for a full hour. Closes #1042
- **The Statistics world map tooltip no longer renders bean or region names as HTML**, which could otherwise be used to inject markup into the page via a bean name (including one pulled in automatically by the bean importer). Closes #1054
- **`GET /api/mqtt/settings` no longer returns the broker password in cleartext**, and a stored password can now be explicitly removed. Responses report `hasPassword` instead of the real value, saving without a `password` field keeps the stored one unchanged, and a new "Remove password" toggle in the Settings UI sends `clearPassword: true` to wipe it outright — previously a stored password could only be overwritten, never deleted. Closes #1050, #1062
- **Downloading a full backup and uploading a shot, bean, grinder, basket, or puck screen photo now each carry their own per-minute rate limit** instead of relying solely on the shared app-wide cap, since both are unusually expensive requests to let one client repeat without limit. Closes #1056
- **The firmware update progress bar now names the component being flashed** — controller firmware, frontend firmware or frontend filesystem, as reported by the machine's own progress endpoint — instead of showing a bare percentage. A multi-component OTA flashes each one in sequence with its own 0-100% cycle, so the bar dropping back to 0% at a component boundary used to look like the update had crashed and restarted. Closes #1085

## [3.0.2] – 2026-09-11
### Changed
- **Documentation cleanup: "app" terminology to match Home Assistant's add-on rename, a shorter armv7 note, a tidier README screenshot grid and a description of the machine valve fields.** Closes #1039

### Fixed
- **The machine firmware check no longer breaks when GitHub is unreachable.** A rate-limited or timed-out latest-release lookup now returns the installed firmware version with `latest: null` instead of failing the whole request, serves the last known result while the failure lasts, and runs on its own timeout independent of the caller — so Home Assistant's machine firmware entity stops showing "Unknown". Closes #1037

## [3.0.1] – 2026-09-10
### Fixed
- **Demo mode's shot detail is no longer empty** — the curve chart, P·Q view and average-pressure/temperature figures now render for demo shots, which since 3.0.0 had been coming back blank. Closes #1034

## [3.0.0] – 2026-09-09

**Back up Home Assistant before updating.** This release replaces the entire add-on backend (Node.js → Go). Behaviour and the on-disk database are unchanged and you can still roll back to 2.x, but take a backup first.

### Changed
- **The add-on now runs on a Go backend instead of Node.js**, with no visible change in behaviour. Closes #977
- **The legacy Node.js/Express backend source has been removed from the repository** — the Go backend has been the only runtime since the #977 cutover; its last in-tree state is archived at tag `archive/node-backend-final`. Closes #1028
- **armv7 (32-bit ARM) is no longer deprecated** — the Go backend cross-compiles a static armv7 image with a pure-Go SQLite driver, so the constraint that prompted the deprecation is gone. Closes #944
- **The `debug_logging` add-on option works the same on the Go backend.** Closes #977
- **The shot annotator's dropdowns are now built via the DOM API** instead of an HTML string, silencing a recurring false-positive security-scan finding with no change in behaviour. Closes #946

### Added
- **The Settings → Farbschema accent picker now offers the same 8 named presets as the per-machine colour theme picker**, and the app accent follows whichever machine is active in the topbar switcher. An existing pick from the old 6-colour set is migrated automatically to its nearest new preset. Closes #1019
- **A third "Auto" option next to Dark/Light in Settings → Theme follows the browser/OS colour-scheme preference live**, without a reload. Closes #1018
- **GaggiMate machines now get first-class support** — foundational GaggiMate integration across the stack, plus a full profile editor: Standard and Pro profiles can be created, edited and deleted from GLP and saved straight to the machine, with a preview chart that mirrors GaggiMate's own profile visualization, and the shot chart overlays the same named phases. Thanks to @Paul-Lukas for the GaggiMate work (#981, #996).
- **The descale operation mode is now surfaced as `isDescaling` in the machine status and live SSE payloads**, mirroring the existing steam/flush live-state fields. Closes #983
- **Backup export/import and the dev-channel raw-database download/upload now show a progress bar (and disable their button) for the whole transfer.** Closes #960
- **Uploaded entity photos are now optimized on save** — downscaled to at most 1600 px on the long edge, re-encoded without camera EXIF/GPS metadata, and stored next to a thumbnail that grid views can request. Existing photos are optimized once in the background on the first start after upgrading. Closes #961

### Fixed
- **The Statistics world map now follows the active Dark/Light/Auto theme** instead of staying stuck on dark colours, and updates immediately if you switch theme while the map is open. Closes #1024
- **The Settings → Farbschema accent, when used as text (star rating, active tabs, sort arrows), is now readable in the light theme for all 8 presets.** Closes #1021
- **The Settings → Theme toggle now correctly highlights whichever of Dark/Light/Auto is selected** — clicking the transport toggle below it used to blank both. Closes #1018
- **The Live tab no longer freezes on stale readings when the live event stream goes silent mid-session** — it falls back to REST polling until the stream recovers. Closes #1016
- **The shot sidebar stays responsive on installs with a very large shot history** — collapsed month groups build their rows lazily, search is indexed, and the sidebar no longer rebuilds itself once per page during a large background load. Closes #969
- **A panic in a background task (live-machine polling, scheduled sync, or a settings fetch) is now recovered and logged instead of crashing the whole add-on.** Closes #993
- **A crafted shot-history file can no longer make the GaggiMate `.slog` parser preallocate a wildly oversized amount of memory.** Closes #992
- **Fetching a GaggiMate machine's shot-history index no longer reads an unbounded amount of data into memory.** Closes #991
- **An MQTT broker host is now checked against the same address-safety guard a machine's own host gets**, including on every automatic reconnect. Closes #988
- **Outbound machine and URL-import connections now pin the exact address the safety guard just validated.** Closes #987
- **A machine's persistent live connection now re-validates its host on every automatic reconnect**, not just when first opened. Closes #986
- **DOCS.md/DOCS.de.md no longer describe GLP Shot Card / Order Card as needing a separate HACS install** — both ship bundled inside GLP Integration. Closes #1007

### Removed
- **The Node.js runtime dependencies, the standalone `docker-compose` Node path, and the Node-only test suites** are gone along with the backend source. Closes #1028

## [2.36.1] – 2026-08-30
### Fixed
- **Correcting a coffee bean's stock now actually sets the remaining weight**, instead of overwriting the bag's original size. Closes #930
- **Milk "Restock" now adds to the existing stock instead of replacing it.** Closes #931
- **Exhausted (0 g) coffee beans can be selected again in the shot annotator**, so you can still log the very last shot from a bag — they now sort after in-stock beans and are labelled "Empty" instead of disappearing entirely. Closes #933
- **Input fields no longer flash white in dark theme when a value is entered or autofilled.** Closes #921
- **Bean card metadata line no longer runs off-screen without truncating in the HA Companion App / installed PWA.** Closes #858

### Changed
- **Bumped the `@napi-rs/canvas` dependency to v1.0.8** (Renovate, #910). Upstream bug-fix release, no code change here.
- **Bumped the `github/codeql-action` digest pin to `db488dd`** (Renovate, #909). CI/tooling only, no runtime effect on the app.

## [2.36.0] – 2026-08-24

### Fixed
- **The power toggle button is now reachable on mobile.** It used to live only in the shot sidebar, which is hidden entirely on mobile screens, so there was no way to switch the machine on or off from a phone. Closes #914
- **Coffee beans with zero remaining stock no longer show up in the shot-annotation bean picker.** Closes #915
- **The Live tab no longer keeps showing stale heating/pressure/weight data after the machine loses power or drops off the network.** Closes #913
- **The Live tab's shot timer no longer keeps counting after a BREW_AUTO shot has actually finished on the machine**, even while the physical brew switch is still up. Closes #904

### Added
- **The Live tab now shows current machine stats (temperature/target, pressure, water level) even when idle**, instead of just "Ready to brew" with no numbers. Closes #905
- **Steam and flush mode are now shown as active states in the Live tab and the animated machine icon** (timer, live temp/pressure readout, dedicated badge), matching the existing brewing treatment. Closes #906

## [2.35.0] – 2026-08-19

### Fixed
- **The armv7 add-on image failed to build.** A recent Node.js dependency bump moved the Docker base image to `node:24-slim`, which Node.js no longer ships for 32-bit ARM — reverted back to `node:22-slim` (current LTS) to keep armv7 devices supported. Closes #903

### Changed
- Internal: switched dependency updates from Dependabot to Renovate (`renovate.json`), matching the same npm dev-dependency and github-actions grouping as before, plus automerge for green minor/patch dev-tooling/CI updates, immediate (unscheduled) security PRs, and weekly lockfile maintenance (CI/tooling only, no user-facing change). Closes #875
- Internal: add a job timeout and retry-wrap the CI Playwright Chromium install step (short per-attempt timeout + 3 retries), so a runner-side apt-mirror hiccup self-heals within one CI run instead of hanging indefinitely (happened today, ~40 minutes uncontrolled). CI/tooling only, no user-facing change. Closes #882
- Internal: merged `version-release-check.yaml` into `test.yaml` as a third job — same triggers, just one fewer workflow file (CI/tooling only, no user-facing change). Closes #880

### Added
- **Frozen coffee portions in the Coffee Library now show their own paused-age badge**, so a portion on ice no longer looks like it's aging at the same rate as the rest of the bag. Closes #856
- **The shot detail screen now shows a large photo panel above the chart on desktop**, floated top-right of the title/verdict/recipe block, instead of leaving that space empty — the existing 22px circular thumb was the only photo shown there before. Closes #850
- **The shot photo panel now shows on mobile too**, shrunk to fit the header's unused space instead of falling back to the tiny 22px thumb. Closes #863
- **The animated machine icon now has a permanent home in the app topbar**, visible on every tab instead of only in the Live view's idle panel — its heating/hot/brewing/steaming states are no longer hidden the moment a shot starts or you switch tabs. Closes #837

### Changed
- **The shot score now sits right under the title on mobile** instead of below the export buttons, filling the empty space next to the (now 100px) hero photo instead of leaving it unused. Closes #865
- **The shot detail screen no longer shows the basket or puck screen on its bean/grinder line** — both are already visible/editable in the annotation panel below, and added noise to this glance-level view without adding value. Closes #867
- **The frozen-portion/frozen-batch icon is now a snowflake** instead of a 4-quadrant grid square that read as a generic tile at small sizes. Same icon everywhere it appears: shot-list badge, Coffee Library badge, freeze button, recipe ice amount. Closes #869
- **The shot detail screen now shows Bohne and Mühle as two separate recipe cards** instead of one long combined string ("bean · grinder · grind setting · baseline") under a single "Bohne & Mühle" label. Closes #871

### Fixed
- **The topbar machine icon no longer shows a sliver of the machine's accent colour poking out below its 44px box.** Closes #887
- **A bean's remaining stock in the Coffee Library no longer displays as a negative number.** Closes #888
- **The dev-build banner covered the topbar and shot-list header on mobile** instead of pushing them down like it does on desktop. Closes #861
- **Coffee Library action buttons could spill off the left edge of the screen on mobile** instead of wrapping to a second line when a bean card had many buttons in its row. Closes #859
- **The new desktop hero photo panel rendered as a square instead of a circle**, unlike every other place the shot photo shows up (the small header thumb, the upload crop editor). Closes #855
- **Topbar machine icon rendered full-size instead of its intended 44px**, overlapping the shot list. Closes #839
- **Topbar showed the active machine's icon twice** once the multi-machine switcher was visible — the old static 15px glyph next to the switcher dropdown duplicated the new animated topbar icon. Removed the redundant one. Closes #845
- **Machine icon's steam knob recolored from light chrome to black**, matching the real machine. Closes #842
- **Shot detail screen repeated the profile name, shot number and bean name twice** — once right under the score, again in the title and recipe line above/below it. The duplicate line is gone. Closes #841
- **Doc screenshots captured the full page instead of just the relevant view.** `scripts/screenshots.mjs` now crops each capture to its view container, cutting the repeated top nav bar out of the generated images. Closes #835
- **GitHub-only CI workflows (build, CodeQL, dependency review, scorecard, dev-image publish, release-drift check) no longer auto-run against the local Gitea mirror.** Gitea Actions picks up `.github/workflows` automatically, so registering the local runner re-ran all of them there too — one accidental run already fired a real CodeQL job. Each now skips outside `github.com`; the `test.yaml` lint/test gate is unaffected and runs on both. Closes #834

### Added
- **The Coffee Library's bean list now shows the last grind setting you used for each bean**, right next to the existing "best combo" line — no more clicking into a bean or digging through shot history to remember it. Closes #829

### Changed
- **Reduced duplicate info on the shot detail screen and sidebar.** The sidebar's grinder name moved out of the row text into a compact grind-setting badge (with the grinder name as a tooltip) so the number you actually check often stays visible at a glance; the verdict subline no longer repeats duration/avg-pressure already shown in the recipe cards; and the separate "Letzter Mahlgrad" chip is now folded into the bean/grinder line itself. Closes #831

### Fixed
- **~20 raw `font-size:.85rem` literals never migrated onto the type scale.** Left over from the redesign, concentrated in Analytics' empty-state messages — now a shared `.empty-note` class on `var(--fs-2)`. Closes #832
- **Removed dead `getElementById('shot-count')` lookups** left over from flattening the sidebar's split-flap counter to plain text — the element they targeted no longer exists, so both were silent no-ops. Closes #775, closes #830
- **Closed out a recurring CodeQL false-positive class and one real gap it surfaced.** Two newly re-flagged `js/xss-through-dom` alerts pointed at sinks already covered by this repo's own `esc()`/`escapeHtml()` helpers; one was confirmed safe and dismissed, but the Coffee Library's blend-origin percent field turned out to be the one interpolated value in that block CodeQL was right to flag — it reached `innerHTML` unescaped, relying entirely on upstream validation rather than escaping at the render site. Now escaped like every other field there. Closes #760

## [2.34.0] – 2026-08-16

### Fixed
- **Settings → Machines showed the same icon for a Gaggiuino and a GaggiMate machine.** The list, topbar switcher and add/edit preview still drew the old pre-redesign single-body icon; they now render the same rectangular-panel vs. round-puck bodies the Live view already used. Closes #822
- **The sidebar's shot-count header is no longer a mechanical split-flap odometer** — boxed digits, monospace font, drop-shadow and flip animation replaced with plain text (bold count, small muted label), matching the redesign prototype's own literal markup. #823

### Changed
- **The last text-glyph buttons (✕/✎) and glyph-prefixed status text (✓/✗) become drawn icons**, matching the rest of the redesign's single visual language for close/delete/edit/success/failure affordances instead of mixing in Unicode symbols. #811

### Fixed
- **Three more toggle-button groups still filled their active state instead of drawing a line, the same anti-pattern already fixed for the top-nav tabs.** The Shots view's Zeit/P·Q Kurve chart toggle, the Analytics trend-range filter and the sidebar sort buttons now match the prototype's bordered "chip" pattern (coloured border + bold text) instead of a solid grey fill. #820
- **The Shots view still had four boxes/pills/photos the redesign was supposed to replace with lines, underlines and text.** The verdict header was a filled panel with the grind advice boxed separately below it (now one plain line: score · advice); the grind-advice colour variants were filled/bordered panels (now a left accent line); sidebar shot rows showed a bean-photo/avatar circle (now text-only); the active top-nav tab was a filled pill (now a 2px underline). #816
- **The share card's score badge told a different story than the app that generated it.** The live UI colours a score green from 90, yellow from 70, red below (`--ok`/`--warn`/`--err`). The share-card renderer had its own, older 80/60 thresholds using the accent colour instead — found while pulling `lib/card.js` onto the redesign's tokens, not introduced by it. Both now agree; the frozen pre-#811 snapshot used by old cached card links is deliberately left on its original logic. #811

### Added
- **The share card now always carries a short install code** (e.g. `A7K2-M94X`), derived deterministically from the install's existing ID so a shared card can always be traced back to the install it came from — no new identifier, no opt-out. #811

### Changed
- **The share card now draws from the same graphite tokens as the rest of the app**, instead of a colour table that had drifted since the redesign started, and its labels are sentence case rather than shouting caps. A legend-chip outline that was stroking in the exact colour of its own fill (invisible in every theme) is fixed along with the rest of the card's line contrast, which measured well under the 3:1 floor for non-text lines. #811

### Fixed
- **A comment broke the stylesheet.** An explanatory comment in `style.css` named the token pattern `--gray-*/--err`; the `*/` inside it closed the comment early, so the remaining prose was parsed as CSS and `npm run build` failed. Nothing caught it beforehand -- the test suite never loaded the file and ESLint does not read CSS -- so a test now parses `style.css` and points at the exact line of any comment that closes itself early. #812

### Added
- **The stamp card.** The achievement catalogue now has a face: a printed cardboard card with seven categories side by side, browsable from the first visit. Every field is identically pre-printed and only the stamp tells them apart — rough ink with a ragged edge, each one sitting a couple of degrees askew, at a fixed angle per badge so it never re-jitters between paints. A category with every badge unlocked gets a diagonal "Full" overprint with the date. No level, no rank, no point score. The card stays paper-coloured in the dark theme too — it is a depicted object, not a panel. #812

### Added
- **Achievement copy in all six languages, and the tests the feature was missing.** The badges now have a name and description in de/en/it/fr/es/nl. #812


### Added
- **The animated machine icon now actually appears** — in the Live view's idle panel, driven by the same poll that feeds the preheat widget. It shows off, heating (filling from the bottom as the machine warms), ready, and brewing with the real weight, time and pressure on its little display. #811


### Added
- **An animated machine icon with live states.** Ported from the "Instrument" prototype: a Gaggiuino (rectangular display) and a GaggiMate (chrome puck) variant sharing one body, with heating/ready/brewing/steaming states — the body fills with the machine's accent colour as it heats, a brew scale gains a cup that fills as two converging streams (never a drip, which would depict channeling), and a milk jug appears with a rotating vortex while steaming. `prefers-reduced-motion` shows the correct static state rather than a frozen frame. Not yet wired into a live view — `machineIconAnimatedSvg()`/`setMachineIconMode()` in `public-src/machine-icon.js` are ready for that follow-up. #811

### Fixed
- **Charts kept dark-theme colours on a light page.** Chart.js was configured with hardcoded hexes rather than the theme tokens, so legends and axis labels measured about 1.3:1 against a light background — effectively invisible. Chart chrome now resolves from the tokens at render time, and switching theme repaints charts that are already on screen instead of leaving them on the old palette. Series colours are untouched. Closes #814
- **The phase shading's labels and divider were fixed light-on-dark** and vanished on a light chart area; they now follow the theme (measured 5.1:1 in the light theme). The translucent phase fills are unchanged.
- **The onboarding banner, the API-port notice and the toast** carried inline dark surfaces with light text, which stayed dark chips on a light page. They use the themed tokens now.
- **The bean QR code was drawn inverted** — light modules on a dark ground. Many scanners cope with that, older ones do not. Fixed to standard dark-on-light polarity in both themes.
- The connection-error message was hardcoded German with a hardcoded red; it is translated in all six languages now.


### Fixed
- **Four buttons were unreadable in the light theme.** The export, share, compare, sync and power buttons filled themselves with a hardcoded `rgba(63,63,70,.5)`, which never inverts — on the light page it composited to a mid grey that left their label text at 3.03:1. They use the themed surface token now. #811

### Changed
- **The shot view's metric tiles became guided lines, and the score ring became type.** Two grids of filled, rounded tiles sat directly above and below the chart; the score sat in a 58px coloured ring. Both are shapes this redesign removes, and the shot card dropped them in the same round. The metrics now read value-first with a hairline between entries, the process row deliberately quieter than the recipe row, and the score reads "99 stark" in the score colour. Thresholds unchanged. #813

### Changed
- **Country flags and star characters replaced by drawn icons.** The flags were built at render time from the country code, so no source scan ever saw them; they rendered in the OS font and degrade to a bare two-letter box on Windows. The resolved country name was always shown next to them, so nothing is lost. Star ratings now use the drawn star, filled or empty via the same path. #811

### Fixed
- **Text sitting ON a semantic fill was unreadable in the dark theme.** The dial-in score chip and score pill put white text on `--ok`/`--warn`/`--err` used as a *background* — measured **2.37:1** to 3.16:1. The earlier audits only ever checked these tokens as text on a surface, never as a surface under text, so the case was invisible to them. New `--on-fill` is black in the dark theme and white in the light one — the reverse of the intuition, because the dark theme's semantic colours are the light, saturated ones. Same mechanism as the existing `--accent-text`.
- **The compare-mode button's white label measured 3.15:1.** Its fill is deliberately a fixed blue that does not invert with the theme, and a comment asserted that this made it exempt; it does not. Darkened along the same hue to `#217cb9`, the first value carrying white text at 4.5:1.
- `test/theme-contrast.test.js` now covers the fill-under-text direction too, and reads three-digit hex — a six-digit-only pattern had silently reported `--on-fill` as undefined.

### Changed
- **The design token layer moves to a cool graphite scale, with a six-step type scale, a spacing ladder and two radii.** Groundwork for the "Instrument" redesign (#811, alongside glp-order-card#90 and glp-lovelace-card#120). `--fs-1..6` replaces 53 distinct font-size literals that stepped in 0.02rem increments, `--sp-1..6` replaces the loose gap/padding values, and `--radius-sm`/`--radius` replace the eight ad-hoc corner values. New `--raised` is the surface step that carries nesting depth without a border, which is what makes the border diet possible at all. The gray scale stays role-based and still inverts under `[data-theme="light"]` — `--gray-200` is always primary text, `--gray-900` always the page background.
- The 6 app accents and 8 machine themes keep their **exact** values. They are audited here, not changed: all six clear 4.5:1 as text on every dark surface (worst: aurora 5.59:1).
- **The rest of the stylesheet now actually uses the token layer above, instead of just having it available.** All 23 `text-transform: uppercase` labels are gone (sentence case, no letter-spacing) and all 53 font-size literals resolve through `--fs-1..6` (down to 6 distinct sizes). Of 96 `1px solid var(--gray-700)` borders, the 26 that wrapped a non-interactive container (stat tiles, info cards, modal cards over their own scrim) were dropped in favour of the surface fill they already had; borders now survive only around things you can click, plus the handful of floating dropdowns/sheets that have no scrim to separate them from the page. 724 gap/padding/margin literals map onto `--sp-1..6`, and 56 repeated `font-family:'Figtree',sans-serif` declarations collapse into one inherited rule on `button, input, select, textarea`. Part of #811.
- **Hardcoded `#fff` on themed surfaces is gone**, in `style.css` and in the inline styles/Chart.js tick colours of `analytics.js`/`index.html` — the single biggest light-theme regression indicator this redesign tracks (white text/lines on a surface that turns near-white in the light theme). Part of #811.

### Fixed
- **Semantic colours failed WCAG AA on the surfaces they actually sit on, in every theme.** The earlier audits (#397, #404) covered the gray scale only, so nothing ever checked green/amber/red against the card and page backgrounds. Measured before this change: `--ok` at **3.00:1** against every light surface, **2.30:1** in Crema light; `--err` at **3.96:1** on the dark card surface. All recomputed; every text role now clears 4.5:1 against every surface in all four theme variants, worst case 4.54:1. Crema gets its own `--err` (dark) and its own semantics (light), since its warmer, narrower surface range does not carry the shared values.
- **The accent was unreadable as text in the light theme, and four of the six accents had no light-theme definition at all** — ocean, aurora, ember and forest kept their dark values on a white ground, measuring as low as **1.54:1** (forest), 1.71:1 (ocean), 1.81:1 (ember). New `--accent-ink` is the accent's text form, darkened per accent to the first value along its own hue that clears 4.5:1 on all four light surfaces; the 18 `color: var(--accent)` sites now resolve through it. **Fills, gradients and glows are untouched**, so the brand colour renders exactly as configured.
- **Four CSS variables were used but never defined**, silently inheriting whatever colour happened to be in scope: `--gray-100` (5 uses, the KPI value colour) and `--gray-300` (19 uses) are now defined in all four theme variants; `--accent-color` (3 uses) and `--amber` (1 use) were typos for `--accent` and `--warn` and are fixed at the call sites rather than aliased.
- `test/theme-contrast.test.js` computes every one of these ratios from the values declared in `style.css` itself, so the palette cannot drift back. Verified it rejects the old values as well as accepting the new ones.

## [2.33.3] – 2026-08-11

### Changed
- **Live view updates faster on a fresh sensor reading.** A WebSocket or MQTT sample now pushes to the Live tab the instant it arrives instead of waiting for the next 1-second poll tick. Closes #708

## [2.33.2] – 2026-08-11

### Changed
- **Sidebar shot counter cleaned up**: removed the redundant "(N)" text next to the flap-board counter, and moved the counter in front of the "Shots" label. Closes #776

## [2.33.1] – 2026-08-11

### Fixed
- **Theme/accent colour swatches (Settings → Machines → Farbe, and the app-wide colour scheme picker) now render as fully filled circles.** They previously showed a visible square edge peeking out from behind the circle on some browsers/GPU drivers. Closes #772
- **Shot-import progress no longer shows the total shrinking mid-backfill** during a large sync. A missing safeguard let two sync attempts overlap and interfere with each other's progress count — shots were never lost, just the on-screen number. Closes #773

## [2.33.0] – 2026-08-11

### Added
- **Standalone Docker install support**, for Home Assistant setups without a Supervisor (HA Container, HA Core, Unraid, TrueNAS SCALE, …): a ready-made `docker-compose.standalone.yml`, plus env-var fallbacks (`GLP_SYNC_INTERVAL`/`GLP_PREHEAT_TIME`/`GLP_ENABLE_ORDERS`/`GLP_DEBUG_LOGGING`) and an optional HA long-lived-token integration (`GLP_HA_URL`/`GLP_HA_TOKEN`) for auto-sync, switch-entity power control and push notifications. Closes #764

## [2.32.0] – 2026-08-11

> ⚠ **Configuration change:** `machine_host`/`switch_entity` are removed from the add-on's Configuration page. Existing values carry over automatically — no action needed. If you manage those fields via automation/scripts through the Configuration tab, switch to Settings → Machines instead, since edits there no longer take effect.

### Added
- **Guided first-run setup wizard**, with a one-click demo-data option and a "Restart setup tour" control in Settings → Machines. Closes #744
- **The Live tab and the sidebar's shot counter now update in real time**, instead of only polling every few seconds. Closes #736, #742
- **Shot-import progress now updates live**, with a reliable completion/failure notification. Closes #735, #738, #740
- **Settings → Machines: "Test connection" now saves the machine automatically first.** Saving any machine also triggers a catch-up shot sync, and new machines show an import-progress indicator. Closes #729, #731, #733
- **Settings → Machines: you can now change the default machine, and delete any machine** — not just non-default ones. Closes #753
- **Settings → Machines: the host field can now be left empty**, to save a machine as "not configured yet". Closes #718

### Fixed
- Shot backfill could permanently get stuck on a single missing shot. Closes #721
- An out-of-range shot id could stop a machine's sync from ever completing again. Closes #719
- The first-run setup wizard didn't reliably open/reopen in a few edge cases (fresh install, after a data wipe, mid "Test connection"). Closes #746, #748, #750, #757
- A newly-configured or reconnected machine could sit empty for up to `sync_interval` before syncing. Closes #725
- Settings → Machines' per-machine shot count could get stuck at 0. Closes #733

### Changed
- `machine_host`/`switch_entity` removed from the add-on's Configuration page — see the note above. Closes #662

## [2.31.0] – 2026-08-07

### Added
- **Optional per-install default values for the shot-logging annotation panel** (Drink Type, Coffee/Bean, Basket, Puck Screen, Grinder, Dose), configurable in a new Settings → "Shot logging defaults" card. Auto-prefilled the moment a brand-new, never-annotated shot's panel is opened (`_applyShotDefaults()`, `public-src/views/shots/annotation.js`) — every prefilled field stays fully editable, and an existing annotation (even a single already-set field) is never overwritten. Backed by a new `GET`/`POST /api/shots/defaults` endpoint (`shot_defaults` kv row, `lib/repositories/ShotDefaultsRepository.js`), same storage pattern as the existing import-provider settings. Requested by a user for "most home baristas use a single primary setup" workflows. Closes #654
- **Firmware update-availability check (#620 Phase 1, backend groundwork — no UI yet).** New `GET /api/machine/firmware/version` alongside the existing `firmware/progress`/`firmware/update` proxy (#597/#599): compares the machine's installed commit-hash version (`GET /api/settings/versions`) against the latest matching release on the firmware's own GitHub project ([`Zer0-bit/gaggiuino`](https://github.com/Zer0-bit/gaggiuino), not the docs-only `gaggiuino`/`GAGGIUINO` org), filtered by the machine's configured `system.releaseChannel` and cached hourly to stay well under GitHub's unauthenticated 60 req/hr rate limit (`lib/machines/gaggiuino/firmware-check.js`). Returns `{ installed, latest, updateAvailable, releaseUrl }`. **Documented, unverified assumption** (flagged explicitly per the issue, not silently treated as confirmed): firmware releases use commit-hash tags rather than semver (`main-<hash>`/`dev-<hash>`, no GitHub prerelease-flag distinction) — `releaseChannel` 0 (stable) and 1 (test) are both mapped to the `main-*` tag line, 2 (debug) to `dev-*`. This has not been confirmed against the OTA-trigger firmware source or a firmware maintainer; if wrong, the comparison could report the wrong update-availability for the test/debug channels. **A second, separate documented assumption**: `updateAvailable` is a raw string comparison of `installed` vs. `latest` with no format/length/case normalization — verified to match exactly (both short, lowercase hex) on the one real machine checked during research, but not guaranteed for every firmware build; if the two ever differ only in case/truncation for the same actual commit, this reports a phantom update indefinitely (never the reverse). Phase 2 (a `glp-integration` HA `update` entity consuming this) is explicitly out of scope for this round — see the PR description. Closes #620
- **Analytics: "Basket Stats" and "Puck Screen Stats" — score/shot-count groupings by basket and puck screen**, alongside the existing Grinder Stats section, same card layout and score-color coding. Baskets/puck screens are pure ID-based library links (`annotation.basketId`/`annotation.puckScreenId`, #635) — previously purely informational, now aggregated the same way Grinder Stats already groups by `annotation.grinder`. Reuses the existing `calcShotScore()` unchanged (no scoring-formula change) and the existing `bean-cards` rendering style. No schema change — the fields were already being recorded. Closes #668
- **The bottom-left status footer now shows how long the machine has been on ("on 2h 14m") instead of the last shot-sync clock time, while it's on.** Reuses `runtime.switchOnAt` (`lib/machine-runtime-state.js`), already tracked for `lib/preheat.js`'s elapsed-time math, exposed additively via `GET /api/status` as `machineOn`/`machineOnSince` — no new tracking added. Falls back to the previous last-sync display whenever the machine is off. Closes #681
- **Swipe from the left screen edge to open the mobile burger menu**, the mirror gesture to the existing swipe-left-to-close on the drawer itself — feels closer to how edge-swipe navigation drawers work on mobile OSes. Closes #682
- **A persistent yellow "⚠ UNSTABLE DEV BUILD" banner across the top of the app on dev-channel builds**, alongside the existing subtle version-badge suffix — much harder to miss that you're not on a real release. Non-dismissible, stacks correctly above the existing update-available and machine-unreachable banners. Closes #683

### Fixed
- **Settings → "Shot logging defaults" (#654): the Grinder field had no autocomplete, unlike the real shot annotation panel's equivalent field**, making it a plain guess-the-spelling text box instead of a pick-from-your-library list. `#annGrinder` already had `attachAutocomplete(el, () => S.coffeeLibrary.grinders.map(g => g.name))` wired up; the defaults card's `#sdGrinder` never got the same treatment when it was added. Closes #691
- **The dev-build banner (#683) sat on top of the topbar/menus instead of pushing them down**, hiding the nav entirely on GLP DEV rather than just occupying its own strip at the top. `body` is `height: 100vh; overflow: hidden` with global `box-sizing: border-box`, so the fixed banner now sets `body.style.paddingTop` to its own height on creation — the flex layout's available height shrinks by that amount instead of the banner overlaying whatever was already at the top. Closes #686
- **Restoring a backup left library/machines/settings/menu/etc. stale until a manual page reload.** The restore confirm handler (`public-src/components/backup-modal.js`) only ever called `window.loadData()` (shots only) before showing the result alert. Now reloads the page once after the alert is dismissed, so everything imported by a scoped or full restore renders immediately. Closes #684
- **The barcode/QR scanner (Library → ⬛ Scan) never worked — black camera preview, immediate `scan_error`, on every install.** `server.js` sends `Permissions-Policy: camera=(), microphone=(), geolocation=()`, added in an earlier security-hardening round (#176) with an empty camera allowlist — disabling camera access for the page entirely, same-origin included, so `getUserMedia()` was refused by the browser before any scanning code ran. The scanner feature (#70) shipped afterward and was broken from day one; confirmed live (zero backend log entries for `/api/library/scan/*` despite repeated scan attempts, proving the failure was purely client-side). Now `camera=(self)` — microphone/geolocation stay disabled, still unused. Closes #677
- **Stopping the add-on (app or dev) from the Supervisor UI always reported an error instead of a clean stop.** `server.js` never registered a `SIGTERM`/`SIGINT` handler. The Node process runs as PID 1 inside the container (`docker-entrypoint.sh` execs into `gosu node`, which replaces itself), and Linux does not apply the default signal disposition to PID 1 unless a handler is explicitly installed — so `docker stop`'s SIGTERM was silently ignored, Supervisor always hit the stop timeout, and Docker force-killed the process (exit code 137), which Supervisor then reported as add-on `state: error` rather than `stopped`. `server.js` now closes the HTTP server and exits cleanly on `SIGTERM`/`SIGINT`, with a short fallback timer in case `server.close()` hangs on an open keep-alive connection. Closes #675

### Changed
- **Consolidated two copy-pasted helpers into their canonical single-source-of-truth files, the same precursor shape as #638/#641/#643/#648 (machine host/switch entity resolution copy-pasted into five files, each accumulating its own bug).** `resolveMachine(rawId)` was duplicated verbatim in `routes/system.js` and `routes/machine-control.js`; `requireSettingsProxySupport()` was reimplemented inline in `routes/mqtt.js` instead of importing the canonical version. `resolveMachine()` now lives in `lib/machines/registry.js` (alongside `hostFor()`/`switchEntityFor()`/`baseUrlFor()`/`apiUrlFor()`); `requireSettingsProxySupport()` is exported from `routes/machine-control.js` for `routes/mqtt.js` to reuse. A new `eslint.config.js` `no-restricted-syntax` rule blocks either from being re-declared anywhere else, so this can't silently re-diverge in a future round. Pure refactor, no behavior change — all existing tests pass unchanged. Found during a proactive tech-debt sweep, not a live bug. Closes #679
- Internal: dev-channel build version format and changelog-path handling adjusted (CI/tooling only, no user-facing change). Closes #687, #689

## [2.30.0] – 2026-08-06

### Added
- **Backup export now downloads as a real `.zip` (`backup.json` + the actual image files) instead of a single JSON file with every photo base64-embedded inside it.** Investigating #657's missing-photos bug surfaced a deeper problem: re-encoding every shot/bean/grinder/basket/puck-screen photo as base64 inside one JSON blob meant an unopenable-without-the-app archive, ~33% size overhead per photo, and — the actual motivation — a whole extra encode/decode step where a bug like #657 could silently drop files. The zip now carries `backup.json` (unchanged shape, minus the embedded `images` field) plus one `images/<filename>` entry per photo, openable in any normal file browser. A new dependency-free `lib/zip.js` (local file headers, CRC32, `zlib.deflateRawSync`/`inflateRawSync` — the same "no new dependency" choice `lib/backup-crypto.js` already made for AES-256-GCM) reads and writes the archive; no archiver/adm-zip/yauzl pulled in. **Restore accepts both formats** — every backup already downloaded before this change (`.json`, base64 images) keeps restoring exactly as before; `POST /api/restore` now branches on `Content-Type`, with the zip path carrying `sections`/passphrase/dry-run as `X-GLP-Sections`/`X-GLP-Passphrase`/`X-GLP-Dry-Run` headers (never a URL query string — same reasoning already documented for why the export passphrase can't go in one) rather than inside the binary body. `GET /api/backup` is untouched, still the legacy self-contained JSON export for any existing bookmark/tooling.
- **Selective backup/restore, an encrypted API-token/MQTT-login section, and a dry-run preview before restoring — filed as #653 shortly after the backup-completeness fix below shipped, and built directly against that request.** ⚙ Settings → Backup & Restore now opens a modal instead of downloading/restoring unconditionally:
  - **Selective sections.** Six independently selectable domains — Shots & library, Maintenance, Orders, Machines, Settings, and the new encrypted secrets section below — usable on both export and restore. A scoped export only contains the sections you picked; a scoped restore only touches those sections and leaves everything else in the database exactly as it was, instead of the previous all-or-nothing wipe-and-replace. `POST /api/backup`/`POST /api/restore`'s `sections` field carries the selection; the plain `GET /api/backup` stays the unscoped, all-sections export for any existing bookmark/tooling. Restoring a scoped export without re-picking sections falls back to the sections it was scoped to on export, so re-uploading a "Maintenance only" file doesn't silently expand to "everything."
  - **API token and MQTT broker credentials, encrypted with a passphrase you choose.** Both were excluded entirely from every export until now — but the API token grants full API access (including this very restore endpoint) and has no "regenerate" button, so restoring from a backup without it meant re-pairing the HA integration and every direct-LAN client by hand. They're now available as an opt-in seventh section: pick a passphrase at export time (AES-256-GCM, scrypt key derivation, Node's own `crypto` module, no new dependency — `lib/backup-crypto.js`), enter it again at restore time. Nothing else in the backup is encrypted or requires a passphrase; GLP never stores the passphrase anywhere, and a forgotten one only costs you those two fields, not the rest of the backup. A wrong or missing passphrase at restore time never fails the whole operation — every other selected section still restores, and the response reports whether the secrets specifically came back so the UI can tell you plainly.
  - **A dry-run preview before anything is written.** The same restore endpoint accepts `dryRun: true` and runs every validation/sanitizer step a real restore does — counting how many shots/maintenance rows/orders/machines would actually be applied (and how many would be dropped as invalid) and whether the given passphrase can decrypt the secrets section — without touching the database or filesystem. The modal now shows this preview before you confirm, instead of the old blanket "all current data will be overwritten, continue?" `confirm()` dialog.
  - New `public-src/components/backup-modal.js` drives both flows from one implementation, so the section list and its labels can't drift apart between export and restore the way `resolveSwitchEntity()` drifted into five copies (#638–#648) — the same reasoning `lib/machines/options-adoption.js` documents for tracked options. `backup_desc` and the modal's own strings are translated in all 6 languages.
- **Backup filenames now include the time, not just the date** (e.g. `glp-backup-2026-08-06_08-32-05.zip`). Two backups taken the same day previously collided on the same `glp-backup-YYYY-MM-DD` filename, forcing the browser to append "(1)"/"(2)" or silently overwrite the earlier one. Closes #660

### Fixed
- **Hardened `lib/zip.js`'s `readZip()` and the barcode-scan proxy route with explicit local guards, closing 3 critical CodeQL findings surfaced when this release merged into `main`.** Both were assessed as false positives — `readZip()`'s only call site already checks `Buffer.isBuffer(req.body)` before calling in, and the barcode-scan route's request host is a hardcoded constant with only a schema-validated digit-only path segment coming from user input — but CodeQL's static analysis doesn't reliably connect a guard in a different function/file to the use site it flags, the same class of false positive this repo hardened against before (see `4efaa94`). Each site now re-asserts its own guard locally, redundant with the existing checks, so both the analysis and any future reader can see the barrier without needing interprocedural reasoning. Closes #665
- **The status dot could stay red for several minutes after the machine was switched on and was already reachable again**, because the one-off sync attempt fired 2s after "machine on" could fail if the physical machine's own HTTP API hadn't finished booting yet — and that failure's `lastSyncError` then sat untouched until whatever was left of the independent, unrelated 5-minute sync schedule. Found live on GLP DEV right after the fix above: `machineReachable` recovered within ~15s (the 1s reachability poll), but the dot stayed red for about 4 minutes. The post-power-on sync now retries a few times a short interval apart (bounded, well under a minute total) instead of a single fire-and-forget attempt, without touching the independent retry-backoff loop `lib/sync.js` already runs on its own schedule. Closes #663
- **Restoring a backup could silently reintroduce a stale `machine_host`/`switch_entity`, permanently out of sync with the add-on's own configuration.** Found while testing on GLP DEV: `machine_host` was set to a new value in the add-on options, then a backup restore (from before that change) put the old host straight back — and it stayed there across every subsequent restart. `registry.restoreMachines()` writes a backed-up machine row directly into the registry, bypassing `lib/machines/options-adoption.js` entirely; since a restore never touches `options.json` itself, the tracked-input baseline used to detect an add-on option change saw no diff on the next start and never re-adopted the still-current option value. A restore now reconciles the restored default machine's `host`/`switchEntity` against the current add-on options immediately afterward, the same way a live option edit would — the add-on's own config always describes this instance's actual machine, regardless of what a restored backup (possibly older, possibly from a different install) says. Closes #661
- **The backup export/restore modal's passphrase and confirm-passphrase fields could show a value left over from a previous open** — e.g. the passphrase field empty but "Passwort bestätigen" still showing dots from an earlier, cancelled export. `closeBackupModal()` reset the modal's mode/bundle state but never cleared `passInput.value`/`passConfirm.value`; `autocomplete="new-password"` only suppresses browser password-manager autofill, not this module's own stale in-DOM value. Both fields are now cleared on every close. Closes #659
- **dev-9 regression: the entire app failed to load (empty sidebar, no shots, no sync) immediately after the zip backup change shipped.** `main.js` wired the restore file input via `document.querySelector('input[type="file"][accept=".json"]')` — a selector keyed off the exact `accept` attribute value. Widening that attribute to `.zip,.json` (for the new zip restore support, same commit) made the selector match nothing; calling `.addEventListener` on the resulting `null` threw during module evaluation and aborted the rest of `main.js`, including the `DOMContentLoaded` handler that loads shots and starts sync — so the whole app rendered its shell but nothing else, with no error visible anywhere except the browser console. Found via the browser console's `Uncaught TypeError: can't access property "addEventListener", document.querySelector(...) is null`. Fixed by giving the input a stable `id="backupRestoreInput"` and selecting by that instead — immune to future `accept` changes.
- **Pressing Enter after typing a passphrase in the backup export modal did nothing — only clicking "Herunterladen" worked.** `#backupModal` (`public-src/index.html`) isn't a `<form>` (deliberately, to avoid an accidental submit-navigation from any focused field given the section checkboxes/preview wiring), and its buttons are `type="button"`, so Enter had no default action to fall back on. Enter in any of the modal's text/password inputs now clicks the confirm button, same as a real form submit would. Closes #656
- **Backup export could silently include only a fraction of the actual shot photos on disk, with no way to tell why.** A real export had 39 shots with a saved photo, but the backup's `images` block contained only 1 of them. `buildBackupBundle()`'s scan of `BEAN_IMAGE_DIR` (routes/backup.js) swallowed every per-file read error silently, so a file that failed to stat/read for any reason (e.g. a permissions mismatch) just vanished from the export with nothing in the log to distinguish it from "there was only ever one photo." Failures are now logged with the filename and error, so a future occurrence is diagnosable instead of an invisible gap. Closes #657
- **Shot photos (e.g. latte-art photos attached to a shot's notes) rendered correctly in the app but were never included in a backup export at all, even though bean/grinder/basket/puck-screen photos already were.** Found while re-testing the images-in-backup fix above: the export derived its file list from a hand-maintained table of "which library entity types can carry a photo" (`beans`/`grinders`/`baskets`/`puckScreens`), and shots — which store their own photo directly on the shot rather than nested under the coffee library — were simply never in that table. `GET`/`POST /api/backup` now read `BEAN_IMAGE_DIR` directly instead: every file actually on disk is included, regardless of which entity type claims it, so this whole class of "forgot to add a category" bug can't recur even for a future photo-bearing entity type. Restore gained the matching half — shot photos now validate and write back with the exact same magic-byte/size/id-derived-filename checks (never taken from the backup file itself) already used for library entity photos, closing the same path-traversal guard for this fifth category.
- **Checking "API token & MQTT login" and entering a passphrase in the backup export modal silently produced a file with no secrets in it at all.** The passphrase was sent and the backend correctly computed the encrypted `secrets` block — but the checkbox itself (`public-src/index.html`) was missing the `class="backup-section-cb"`/`value="secrets"` attributes `checkedSections()` (`public-src/components/backup-modal.js`) reads to know what's selected, so it was invisible to that collector regardless of whether it was checked. `sections` therefore never included `"secrets"`, and the backend correctly (but silently) dropped the block it had just built. Also fixed a smaller instance of the same class of bug found while reviewing this: the rail-footer status dot mirrored the main status dot's color but not its tooltip text when the machine went unreachable (#655, below), so it showed the right color with a blank hover title.
- **Opening the restore modal and toggling a couple of section checkboxes could hit "Rate limit exceeded" before the Restore button was ever clicked.** The new dry-run preview (fires on every section-checkbox toggle and debounced passphrase keystroke, see `#653`'s entry above) shared `POST /api/restore`'s rate limit with real, destructive restores — 3 requests/minute, sized for how often someone actually wipes and replaces their database, not for live UI feedback. A handful of normal interactions with the modal could exhaust that budget on read-only preview traffic alone. Dry runs now draw from their own, more generous limit (30/min, matching the pattern `routes/library/scan.js` already uses for similar preview-style traffic); real restores keep the original 3/min cap unchanged.
- **The status dot (top and rail) stayed green for hours or days after the machine was switched off, and the Live tab kept showing "Ready to brew" long after shutdown.** Reported as #655: "status dots stay green even though the machine has been off for hours/days; Live tab shows Ready to brew 10+ minutes after power-off; switching from mDNS hostname to a fixed IP made no difference." Three compounding causes, all in the reachability plumbing rather than in reachability detection itself (`lib/poll.js`'s 1s status poll and its 3s axios timeout were already correct): (1) the status dot (`public-src/components/status.js`) never read `machineReachable` at all — only `lastSyncError`/`lastSync`, which `lib/sync.js`'s `syncShots()` never touches when a configured HA switch entity reports the machine off, since its early return happens before any network call; (2) `GET /api/live/data` (`routes/system.js`) never returned `machineReachable` either, so a powered-off machine (`state.liveAccum === null`) was indistinguishable from an idle-but-reachable one, and the Live tab fell into its "ready" fallback; (3) the deeper root cause — `state.machineReachable` itself froze at its last value once the machine was switched off, because `lib/poll.js`'s `checkAndApplyMachinePower()` stops the only frequent reachability prober (`pollViaGaggiuinoStatus`, via `stopLivePolling()`) without ever setting `state.machineReachable = false` itself, and the mDNS→IP hostname change in the report never had a chance to matter because that code path was never reached. Fixed at all three points: the status dot now treats `machineReachable === false` as its highest-priority signal (still deferring to `lastSyncError` when the machine is reachable but a sync fails for other reasons); `/api/live/data` now includes `machineReachable`, and the Live tab renders a new explicit "unreachable" state (red badge/icon, translated in all 6 languages) instead of falling back to "ready"; and `checkAndApplyMachinePower()` now sets `state.machineReachable = false` itself the moment the switch entity's own "off" report is seen, the same signal `syncShots()` already trusts to skip its network call — no separate stale-timeout mechanism needed. `syncShots()`'s switch-off early return deliberately still leaves `lastSyncTime`/`lastSyncError` untouched: since the dot is now driven by `machineReachable` first, an old "last synced" timestamp next to a correctly red dot is accurate, not misleading.
- **`GET /api/backup` exported only 5 of the app's 10 database tables, so `POST /api/restore` silently threw away everything else.** Found while testing a real backup taken from a production install (172 shots, 8 beans) on a fresh instance: the maintenance page came back with every task showing "never done" and an empty log, despite the source install having a maintained history. `maintenance`, `maintenance_log`, `orders`, `machines` and the `kv` settings table (order menu, notification routing, import preferences, MQTT transport settings) were never part of the export at all — restoring a backup silently discarded all of it with no warning. Two further gaps surfaced during the fix: (1) `trash` *was* exported but `POST /api/restore` never read it back, and the trashed shots' own data was missing from the `shots` array in the first place, so the recycle bin was unrecoverable even though the backup file looked like it contained one; (2) bean/grinder `image` fields only ever stored a file extension (e.g. `"jpg"`), never the image file itself, so a restored library pointed at photos that had never been backed up and rendered as broken/blank thumbnails instead of a clean "no photo". All five now round-trip: images are embedded as base64 (validated against magic bytes and a strict id-derived filename on restore — a filename is never taken from the backup file itself, closing off path traversal), machines restore with their original ids so the `machine_id` columns other restored rows reference stay valid, and MQTT broker username/password are deliberately *excluded* from the export (this JSON file routinely ends up in Downloads/cloud backups; restoring one never overwrites locally configured MQTT credentials either). **Existing backup files made before this fix do not contain this data and cannot be used to recover it** — the maintenance log, orders, machine configuration, app settings, trash bin and library photos of a pre-fix backup are gone if the only copy was that file; take a fresh backup after upgrading. Old-format backups still restore cleanly (verified against the actual file from the report above) since every new field is read as optional, exactly like `coffee_library` already was. `backup_desc` updated in all 6 languages to describe the real scope instead of the old shots/library/notes-only wording.
- **`lib/sync.js`'s `fetchMachineVersion()` was the one remaining place still resolving the machine host straight from `options.json` instead of the registry** — missed by #641/#648, which fixed every other host call site. It's called every 30s from `backgroundHaCheck()` and sets `state.machineReachable = false` on failure, so a machine correctly rehosted via Settings → Machines could still be shown as unreachable. Now goes through the same registry facade as everything else (see below).
- **Introduced a single config facade for machine host/switch-entity resolution (`registry.hostFor()`/`switchEntityFor()`/`baseUrlFor()`/`apiUrlFor()` in `lib/machines/registry.js`) and removed every hand-written copy of the resolution logic it replaces.** #638, #641, #643 and #648 were four separate bugs with the same root cause: an `opts`-shaped signature (`getMachineUrl(loadOptions())`) that looks correct at every call site even when reading straight from possibly-stale `options.json` is the wrong thing to do. #643 alone had the same three-line `resolveSwitchEntity(opts)` copied into five files (`routes/system.js`, `lib/preheat.js`, `routes/orders.js`, `lib/poll.js`, `lib/sync.js`); #641/#648 added `resolveMachineHost(opts)` variants on top. All of those (plus `lib/data.js`'s `loadOptions()`, previously duplicated a second time in `lib/machines/registry.js`) are now one implementation each. Semantics preserved exactly: `hostFor`/`baseUrlFor`/`apiUrlFor` prefer the registry's host, falling back to `options.json` only when the registry has no usable host; `switchEntityFor` returns the registry's value even when it's `null` (an explicitly cleared field means "not configured", #643) and falls back to `options.json` only when there's no default-machine row at all. `lib/data.js`'s `getMachineUrl()`/`getMachineBaseUrl()` stay as the underlying URL normalizers the facade wraps — no longer imported directly outside of the facade itself. A new ESLint rule (`no-restricted-syntax` on `opts.machine_host`/`opts.switch_entity` property access, `eslint.config.js`) makes the old pattern a hard lint error everywhere except the three files that legitimately read `options.json`. New `test/settings-take-effect.test.js` covers the facade directly (including the #643 "cleared registry value must not fall back to options.json" case) plus the consumers that had no live-registry test coverage yet (`fetchMachineVersion()`, `GET /api/switch`, `POST /api/switch/toggle`, `GET /api/status`'s `switchEntity`/`machineUrl` fields). `routes/system.js`'s `GET /api/status` also now resolves its `machineUrl`/`machineHostname` display fields through the registry — the only call site of this class actually found still reading `options.json` unconditionally, cosmetic (display-only, no functional gating) but the same bug shape as #638. Local refactor, not released as its own version bump.
- **A switch entity configured in the Home Assistant add-on options never reached the app if it was set after the add-on's first run.** Reported by a user on v2.29.0: "configuring the switch in the HA add-on configuration wasn't changing anything, but once I added my entity directly under Settings → Machines, the power switch popped right back up next to Sync." Two correct decisions combined into a gap: `registry.ensureDefaultMachine()` seeds machine #1 from `options.json` only while the machines table is still empty, so an option set later never reached the registry; and #643 then made every consumer read the registry, deliberately treating an empty registry `switchEntity` as "not configured" so that *clearing* the field in Settings actually sticks. Anyone who configured `switch_entity` in the add-on options after that first run was left with a NULL registry row that nothing would ever fill — no error, no log, just a power button that never appeared. A read-time fallback to `options.json` cannot fix this without re-breaking #643: it would resurrect the old value on every read and make the field unclearable. `options.json` is therefore now treated as a *tracked input* (`lib/machines/options-adoption.js`, run once at startup): `machine_host` and `switch_entity` are compared against the value seen on the previous start (stored in the existing `kv` table), and a **changed** add-on option is adopted into the default machine's registry row while an **unchanged** one is ignored — so an edit made in Home Assistant takes effect, and an edit made in the app (including a deliberate clear) always wins over an option that hasn't moved. On the first start after this upgrade there is no previous value to compare against, so the add-on option is adopted only into an empty registry field, which repairs exactly the stranded installs described above. `machine_host` is never cleared this way: an emptied add-on option means "leave it alone", not "forget the host", since the app would otherwise lose its only route to the machine. An option that is *absent* from `options.json` entirely is likewise never adopted, and is kept strictly distinct from one the user emptied: the Supervisor writes every key defined in `config.yaml`'s schema, so an absent key means the option was removed from the schema (the planned deprecation of `switch_entity`) or that there is no `options.json` at all (a standalone Docker install) — treating either as a deliberate clear would wipe the configured switch entity of every install on a single upgrade.
- **Form fields with suggestions (grinder, bean variety/process, grinder burr type, recipe profile/bean) rendered with the browser's native `<datalist>` UI, which looked visually inconsistent with the rest of the app and was unreliable to tap on Android/Chrome.** Reported by a Pixel/Android-Chrome user: "adding a grinder opens a somewhat different UI menu style compared to the rest of the app, and tapping it on mobile doesn't seem to work for me always." `<datalist>` is rendered entirely by the browser (a known cross-platform styling/tap-reliability limitation, not fixable from the input side), so all six affected inputs (`annGrinder`, `beanFormVariety`, `beanFormProcess`, `grinderFormBurrType`, `recipeFormProfile`, `recipeFormBean`) now use a new reusable in-app autocomplete component (`public-src/components/autocomplete.js`) styled with the app's own dropdown tokens instead. Free text stays valid at all times, exactly like `<datalist>` did. Selection reacts to `pointerdown` on a suggestion rather than `click` — the actual mechanism behind the Android bug: a plain click handler can miss because the input's `blur` (which would hide the list) fires before the click ever reaches the option; `pointerdown` with `preventDefault()` keeps the input focused so that race never happens. Full keyboard support (arrow keys, Enter, Escape) and combobox/listbox ARIA. The suggestion sources (`S.coffeeLibrary.beans`/`.grinders`, `S.machineProfiles`, the static variety/process/burr-type lists) are read live on every keystroke, so no separate "populate the list" step was needed to keep them in sync with library edits.
- **Tab bars (Coffee Library's 7 tabs, and the shot chart's Zeit/P·Q tabs) had no way to scroll on narrow screens, so the whole page scrolled sideways instead.** Reported by the maintainer for the mobile Library view. `.lib-tabs`/`.chart-tabs`/`.fs-tabs` were plain `display:flex` with no `overflow-x`, and since `#main` has `overflow-x:hidden`, a tab bar wider than the viewport dragged the entire page horizontally instead of just the bar. All three now share one new `.tabs-scroll` class (`overflow-x:auto`, hidden scrollbar, `-webkit-overflow-scrolling:touch`, non-shrinking tab children) instead of each bar needing its own copy of the fix.
- **Barcode scan (EAN/UPC → Open Food Facts lookup) was completely dead for every user.** `server.js`'s CSP pins `connect-src` to `'self'` (deliberate hardening — `config.yaml` advertises the app as "all local, no cloud"), so the frontend's direct browser `fetch()` to `world.openfoodfacts.org` was always blocked; the surrounding `try/catch` swallowed the failure and showed the same generic `scan_error` with nothing logged, so the feature just silently never worked for anyone. Added a backend proxy route (`GET /api/library/scan/:barcode`, `routes/library/scan.js`) that validates the barcode (8/12/13/14 digits only, via a new `scanBarcodeSchema`), applies the same `assertPublicHost()` SSRF hardening and byte-limit pattern the bean-import route uses, and returns only the fields the bean-import form needs. The frontend now calls this relative route instead — HA-ingress-safe — and the CSP itself stays untouched. The proxy also distinguishes "product not found" (404) from "lookup failed" (502), instead of one silent catch-all error.
- **Add-on log timestamps were hardcoded to German locale/Europe-Berlin time regardless of the container's actual timezone.** `lib/helpers.js`'s `log()` used `new Date().toLocaleString('de-DE', { timeZone: 'Europe/Berlin' })` unconditionally — for anyone outside Germany the add-on log (the primary support channel) showed times that couldn't be correlated with anything, in a comma-separated locale format that doesn't sort. Replaced with a new `formatLogTimestamp()` that reads the `Date` object's own local fields (which already resolve against whatever `TZ` HA/Docker set) and renders a fixed-width, sortable `YYYY-MM-DD HH:mm:ss`.
- **An unrecognized browser language silently fell back to German instead of English, both client- and server-side.** `public-src/state.js` set `S.currentLang` from `navigator.language` with no check against the languages GLP actually ships, and `i18n.js`'s `t()` fell back to `TRANSLATIONS.de` for any unsupported language — so a browser set to e.g. Portuguese, Polish or Swedish saw the entire UI in German, not English. `state.js` now validates against `TRANSLATIONS` and falls back to `en`; `t()`'s per-key fallback now also prefers `en` over `de`. The same bug existed server-side: `lib/ha.js`'s `getHaLanguage()` and `lib/notify-i18n.js`'s `notifyT()` both defaulted to `'de'`, so a standalone Docker install with no Supervisor token got German push notifications by construction — both now default to `en`. The ~14 call sites across `public-src/components/` and `public-src/views/` that each duplicated their own `LOCALE_MAP[S.currentLang] || 'de-DE'` for date/time formatting are consolidated into a single `localeFor()` helper in `public-src/constants.js`, which carries the same English fallback.

## [2.29.0] – 2026-08-04

### Added
- **Baskets and Puck Screens as new Coffee Library entity types, alongside beans/grinders/recipes/milks.** Two new Library tabs (grinder-style layout: list + edit/delete + photo upload) with enum fields — wall type/shape for baskets, thickness for puck screens. Shots can now be linked to a specific basket and puck screen the same ID-based way beans already are: a Basket/Puck-Screen select next to the bean select in the shot annotation panel, wired into the recipe card chip, CSV export, and `.shot` label export. Translated in all 6 languages (de/en/it/fr/es/nl). While implementing the restore-sanitizer wiring for the two new entities, also closed a pre-existing gap where milks were the only library entity never re-sanitized on `/api/restore` (beans/grinders/recipes already were). Closes #635

### Fixed
- **Editing the default machine's switch entity in Settings never actually took effect.** Same root cause as #638, one field over: `lib/poll.js`'s `checkAndApplyMachinePower()`, `lib/preheat.js`'s `buildPreheatResponse()`/`_checkReadyByPreheat()`, `lib/sync.js`'s `syncShots()`, `routes/orders.js`'s `_getPreheatInfo()`, and `routes/system.js`'s `/api/status`, `/api/switch`, `/api/switch/toggle`, `/api/preheat/ready-by` all resolved `switch_entity` straight from `options.json`, ignoring `registry.updateMachine()` writes entirely — so after editing the switch entity (or configuring it for the first time) in Settings, preheat-ready notifications, the Ready-by auto-switch-on, and the manual power toggle kept acting on the old (or no) entity. All of these now resolve `switch_entity` from `lib/machines/registry.js`'s `getDefaultMachine()` first, falling back to `options.json`'s `switch_entity` only when there's no default-machine row at all — an explicitly cleared registry value correctly means "not configured" rather than silently reverting to a stale `options.json` value. Closes #643
- **Editing the default machine's host in Settings never actually took effect for live polling or periodic sync.** `lib/poll.js`'s `pollViaGaggiuinoStatus()` and `lib/sync.js`'s `syncShots()` both resolved the target host straight from `options.json`'s `machine_host` on every call, ignoring `registry.updateMachine()` writes to the `machines` table entirely — so after editing the default machine's host, the app kept polling/syncing the *old* host forever, with no error and no indication anything was wrong. Both now read the default machine's current host from `lib/machines/registry.js`'s `getDefaultMachine()` first (the same registry-is-source-of-truth pattern `syncOtherMachines()`/`syncMachineShots()` already use for non-default machines), falling back to `options.json`'s `machine_host` only if the registry has no usable host yet. Closes #638
- **Hardened against a latent process-crash risk: an unguarded async rejection inside a 30s poller could have killed the entire backend, not just that poller.** An audit found `server.js` had no global `process.on('unhandledRejection', ...)` handler, and two `setInterval` callbacks (`lib/preheat.js`'s `startPreheatWatcher()` calling `_checkPreheatNotify`/`_checkReadyByPreheat`, and `server.js`'s `setInterval(backgroundHaCheck, 30000)`) called async functions bare, with no `await`/`.catch()`. Both were latent only — every awaited call inside those functions already has its own internal try/catch — but Node ≥15 terminates the whole process on an unhandled promise rejection by default, so a future change removing one of those inner try/catches would have silently killed the backend instead of just that poller. `server.js` now installs a global `unhandledRejection` handler that logs via the existing `log()` helper instead of crashing, and both interval callbacks now guard themselves with `.catch(err => log(...))`, mirroring the guard style `lib/poll.js`'s `pollLive`/`lib/sync.js`'s `scheduleNextSync` already use. No behavior change under normal operation. Closes #642
- **`shots/index.js`'s `loadData()` had no guard against overlapping calls.** It's fired unawaited from at least 6 independent triggers (init, the reload-data button, `live.js`'s post-brew `setTimeout`, `status.js`, `sidebar.js`, `onboarding.js`) with no coordination between them — if two calls overlapped and their responses arrived out of order, a slower earlier call's stale response could overwrite `S.allShots`/`S.shots` moments after a faster later call already wrote the current data, transiently reverting the sidebar/shot list (e.g. a just-finished shot disappearing) until the next poll or manual reload. Now uses the same monotonic request-generation-token pattern `loadMachineProfileList()` already established in `library-profile-editor.js` (#521): only the call that's still the latest one when its response lands is allowed to write state; a stale response is dropped silently. Closes #644
- **Four low-severity findings from the 2026-08-04 audit, bundled together since none warranted their own round.** (1) The dev-only `/api/debug/machine` endpoint (`routes/system.js`, gated behind `NODE_ENV !== 'production'`) still resolved the polled host straight from `options.json`, same stale-host bug #638 fixed elsewhere — now goes through the registry via a new `resolveMachineHost()` helper. (2) `routes/maintenance.js`'s `machineHostname()` had the same issue for the display/log-only hostname text stored on maintenance log rows — cosmetic (a host edit only affected which hostname string future log entries showed), same registry-first fix. (3) `views/library.js`'s bag-history block rendered `bg.roastDate` into `innerHTML` without `esc()`, unlike every sibling field there (`batchNumber` etc.) — not reachable via the UI (`type="date"` input), only via a crafted direct API call or a compromised import/backup-restore path; now wrapped in `esc()` for defense-in-depth consistency. (4) `views/analytics.js`'s world-map `countries-110m.json` fetch had no request-generation-token guard, unlike the pattern `library-profile-editor.js`/`shots/index.js` (#644) already use — added the same guard, low-impact since it's a static asset cached in `_worldTopo` after the first load. Closes #648

## [2.29.0] – 2026-08-04

### Changed
- **`scripts/dev-stats.mjs` (generates `DEVELOPMENT.md`) now reports the real Claude Pro subscription cost instead of a token-based estimate, and adds an hours-of-development estimate.** The old "Rough cost estimate" section multiplied changed lines in Claude-co-authored commits by an assumed tokens-per-line constant, then applied a price table (`scripts/dev-stats.pricing.json`) — modeling pay-per-token API billing that has no relationship to the flat-rate Claude Pro subscription actually used ($20/month, paid regardless of usage). The pricing file and all line/token-cost math are removed; the new "Claude Pro subscription cost" section is `monthsSinceStart × $20`, where a partial calendar month still counts as a full month. A new "Hours of development (lower-bound estimate)" section clusters each repo's commit timestamps into working sessions (commits within a 2-hour gap join the same session, each session gets a 30-minute lead-in credit ahead of its first commit — the git-hours heuristic), summed per repo and combined, and is explicitly labeled as a lower bound derived from commit timestamps only since long AI-agentic sessions can run for hours between commits. All three constants (`CLAUDE_PRO_MONTHLY_USD`, `SESSION_GAP_HOURS`, `SESSION_LEAD_IN_MINUTES`) live near the top of the file for easy tuning. Closes #623

## [2.28.0] – 2026-08-04

### Added
- **In-app "What's New" changelog in Settings.** New releases were previously only documented in `CHANGELOG.md`, GitHub release notes and the wiki's Home page — none of which are visible from inside the app itself, so a user could easily miss a recent capability (surfaced by the v2.25.0–v2.27.0 round: per-machine theme driving the app UI, notification toggles, MQTT transport — three genuinely new things nothing in the app pointed at). A new always-visible "What's New" card at the top of Settings lists the last 8 releases, newest first, each with 1-3 short highlight bullets. Sourced from a new hand-maintained `lib/whats-new.js` — a small structured `{version, date, highlights}` array, not generated from `CHANGELOG.md`'s Markdown, kept in sync by convention (a new entry is added by hand alongside every release, documented in `CLAUDE.md`). Same isomorphic backend/frontend sharing mechanism `lib/machines/theme-presets.js` already uses (`vite.config.js`'s `commonjsOptions`), so no new backend route was needed. Highlight text is English-only (not run through i18n) — historical release notes aren't practical to translate, same reasoning as shot annotations/tasting notes staying user-authored/English-source; only the card's title/description are translated in all 6 languages. Closes #610

## [2.27.4] – 2026-08-04

### Fixed
- **Stale live-WS session leak when a machine is removed or re-hosted.** `lib/gaggiuino-live-client.js`'s persistent-WS-session cache (#597, keyed by machine `baseUrl`) never evicted an entry, so deleting a machine from the registry or editing its host left the old baseUrl's session retrying every 3s forever — an unbounded resource leak/log-noise source over a long-running add-on process (not reachable by an end user, no observable behaviour change). `lib/machines/registry.js`'s `deleteMachine`/`updateMachine` (on a host change) now evict just that one machine's session via a new targeted `disconnect()`/`disconnectForHost()`, leaving every other machine's live session untouched — unlike `disconnectAll()` (`routes/mqtt.js`'s settings-save flow), which intentionally drops every session because the MQTT broker connection is genuinely global. `lib/gaggiuino-mqtt-client.js`'s own session cache was checked for the same leak shape and doesn't have it: it's keyed by the single global broker connection descriptor, not per machine, so there's nothing for machine add/remove/edit to evict there.
- **`c_service_test` (component-test commands: pump/valve/LED) would always time out, even on success.** Live-verified against `gaggia.intern` (#600's second finding): unlike every other `c_*` command, the machine never sends a `d_resp` acknowledgement for `c_service_test` — the actual completion signal is a `d_notif` push (`"Service test complete"`). `lib/gaggiuino-ws-client.js`'s `sendCommand()` now also accepts a matching `d_notif` as success, but only for `c_service_test` specifically — every other command (opmode/tare/save-settings/save-active-profile) still relies on `d_resp` exactly as documented and previously live-verified. `ServiceTestCommandDto`'s field numbers themselves are now confirmed correct (LED peripheral, live-tested — briefly flashed as expected). Closes #600

## [2.27.3] – 2026-08-04

### Fixed
- **MQTT/WS live values (temperature/pressure/weight) didn't actually update any faster than the existing 1s REST poll, defeating the point of #598's push-based transport.** `lib/machine-state.js`'s `deriveMachineState()` merged the additive fields (#597/#598: `pumpFlow`, `weightFlow`, `waterTemperature`, relay states, fault flags) from the active transport's cached snapshot, but kept reading `temperature`/`pressure`/`weight` themselves from the REST `/api/system/status` poll only — `live.sensorSnap` carried fresher values for those three the whole time, just unused. Now prefers `sensorSnap`'s values whenever the active transport (WS or MQTT) has a fresh cached snapshot, falling back to the REST-derived values exactly as before when it doesn't (transport not yet connected, or its own staleness check has expired it) — backward compatible, verified against every pre-#597 test in `test/machine-state.test.js`. `targetTemperature` stays sourced from REST/the active profile as before: it's a configured setpoint, not a live sensor reading, and neither transport's decoded message carries an equivalent field. `isBrewing` also stays sourced from `status.brewSwitchState` rather than `sensorSnap.brewActive`/`.brewSwitchActive` — the MQTT transport only maps the former, so the latter would behave inconsistently between WS and MQTT if used for brew-start/stop detection. Closes #615

## [2.27.2] – 2026-08-04

### Fixed
- **Machine-level notification toggles (preheat-ready, low-stock) are now reachable when Orders is disabled.** #603 placed all 5 per-notification-type toggles inside the Orders admin panel's "Push notifications" section, but that whole panel only renders when `enable_orders: true`. Two of the five — `notify_preheat_ready` (`lib/preheat.js`) and `notify_low_stock` (`lib/services/LibraryService.js`) — fire regardless of Orders being enabled, so users without Orders had no way to mute them. Those two now live in an always-visible "Notifications" card on the main Settings page (`public-src/components/notify-settings.js`), reading/writing the same `/api/orders/settings` blob (that route was never gated on `enable_orders`, only the Orders UI/nav tab was — no backend change needed). `notify_shop_state`, `notify_new_order` and `notify_order_status` stay in the Orders panel, since they're meaningless without Orders enabled. Closes #614

## [2.27.1] – 2026-08-03

### Fixed
- **No visibility into which live-data transport (WebSocket/MQTT) is active or whether data is flowing.** `lib/gaggiuino-mqtt-client.js` now logs once on a successful broker connect, and once when the first `sensors`/`system` MQTT message actually arrives after a (re)connect (not on every message, to avoid log spam). `lib/live-transport.js` now logs once whenever the effective transport for the default machine's live-data read actually changes, so switching the Settings toggle can be confirmed from the logs alone. Closes #611
- **Top-level architecture diagram in the Documentation tab didn't mention MQTT as an alternative to the WebSocket sync path.** Annotated the Gaggiuino Machine → GLP App arrow in both DOCS.md and DOCS.de.md. Closes #612

### Security
- Bumped `ip-address` (transitive via `express-rate-limit` and `mqtt`'s `socks` dependency) to 10.4.0, resolving 3 Dependabot alerts (2 medium, 1 high) for SSRF/trust-boundary misclassification bugs fixed upstream. This repo's own SSRF guard (`lib/ssrf-guard.js`) uses Node core `net`/`dns` directly and wasn't itself affected; the exposure was in `express-rate-limit`'s IP-based rate-limit keying.
- Bumped `brace-expansion` to 5.0.9, resolving a regular-expression denial-of-service advisory (GHSA-rgw5-rvv9-x895).

## [2.27.0] – 2026-08-03

### Added
- **MQTT as an alternative live-data transport, selectable in Settings ("Live connection: WebSocket / MQTT"), with Supervisor broker auto-discovery.** Builds directly on #597's WS live-state cache/event seam (`lib/gaggiuino-live-client.js`): a new `lib/gaggiuino-mqtt-client.js` subscribes to the Gaggiuino's own MQTT-published topics (`<prefix>/sensors`/`system`/`shot`/`profile/active`/`maintenance`/`notification`/`status`, per the machine project's own `MQTT.md`) and translates the `sensors`/`system` JSON payloads into the exact same field names `lib/gaggiuino-proto.js`'s `SensorStateSnapshotDto`/`SystemStateDto` decode WS pushes into — a new `lib/live-transport.js` dispatches every `GET /api/machine/live`/`GET /api/machine/status` cache read to whichever transport is active, so `glp-integration` and the rest of the app stay completely unaware of which one is running underneath (zero changes needed there). Broker connection details (`services: [mqtt:want]` in `config.yaml`) are auto-discovered from the HA Supervisor's `/services/mqtt` endpoint and pre-filled in Settings, with manual host/port/user/pass entry as a fallback for installs with no registered MQTT service; a one-click "Apply to machine" button points the Gaggiuino's own MQTT client settings at the same broker via the #597 settings proxy. MQTT only ever applies to the default machine — additional multi-machine-registry (#317) machines always keep using their own WebSocket session, since the broker/topic-prefix is scoped to one physical unit. Command writes and the machine's own native HA MQTT Discovery stay explicitly out of scope. Tested against a real in-process MQTT broker (`aedes`), not just mocked payloads. Closes #598

## [2.26.0] – 2026-08-03

### Added
- **Per-notification-type toggles in Settings.** Every automatic notification the app sends — preheat-ready, low-stock bean warning, shop opened/closed broadcast, new order to barista, and order accepted/completed/declined to customer — now has its own on/off switch in the Orders admin panel's "Push-Benachrichtigungen" section, next to the existing barista-notify-service picker. Stored alongside the rest of the orders settings (`loadOrdersSettings`/`saveOrdersSettings`) so preheat-ready and low-stock notify config lives in the same place as the order notifications that already used it, rather than splitting across `config.yaml` and the JSON-backed orders settings. All five default to on, so existing installs keep their current notification behavior unchanged until a toggle is explicitly turned off. Closes #603

## [2.25.0] – 2026-08-03

### Added
- **The default machine's per-machine colour theme (#594/#595, previously icon-only) now drives the whole app's accent colour.** When the default machine has a theme configured, its resolved `{a,b}` hex stops are applied as the app-wide `--accent`/`--accent-from`/`--accent-to` (Settings' "Farbschema" swatch picker, `style.css`'s `[data-accent="..."]` presets), recomputed live whenever machines load or the default machine's theme is edited — no reload needed. `--accent-text` (readable text/icon colour on a full-strength accent fill) is derived from the darker of the two gradient stops using the same luminance/0.179-WCAG-crossover approach as the Lovelace card's `_applySemanticColorContrast()`, and `--accent-glow` from a 15%-alpha wash of the first stop. The swatch picker itself keeps working exactly as before when the default machine has no theme set (this is additive, not a replacement) — while a machine theme is active, its swatches stay clickable (still recording the preference for later) but are visually dimmed with an explanatory note so it's clear why picking a swatch has no visible effect. Only the *default* machine's theme drives this — non-default machines' themes stay icon-only, matching the existing default-machine-only scope elsewhere in this codebase. Closes #604

## [2.24.0] – 2026-08-03

### Added
- **Per-machine colour theme (8 presets + custom flat colour/gradient) and a new detailed Gaggia Classic machine icon rendered in the machine's own theme.** The machine form now has a swatch picker (8 curated coffee-themed presets, "none", or a custom colour with an optional two-stop gradient); the picked theme is stored on `machines.theme` as either `{"preset":"<key>"}` or `{"a":"#rrggbb","b":"#rrggbb"}` (flat colour when `a === b`) — this is the stable contract the Lovelace cards will consume in a later round (documented in `lib/db.js`'s machines table comment and `DOCS.md`). The new icon (`public-src/machine-icon.js`) renders in that theme colour in the machine list, the machine form preview, and the topbar machine switcher, and falls back to the app's existing accent gradient when no theme is set or a stored value fails strict `#rrggbb` validation. Closes #594
- **Gaggiuino settings/control API proxy (backend, no UI yet) — phase 1 of making `glp-integration` a full replacement for the community ALERTua/hass-gaggiuino integration.** New `/api/machine/*` routes (`routes/machine-control.js`) proxy the machine's own settings (`GET/POST /api/settings/*`), operation-mode/tare/service-test/save-active-profile commands, and firmware OTA endpoints, all Gaggiuino-only (`adapter.capabilities().settingsProxy`, 501 for GaggiMate). `lib/gaggiuino-proto.js` gained `UpdateSystemStateCommandDto`/`ServiceTestCommandDto`/`SensorStateSnapshotDto`/`SystemStateDto` (transcribed from the machine project's own published WS API doc) and `lib/gaggiuino-ws-client.js` a `sendCommand()` path that correlates by the generic `d_resp` ack instead of a specific push. A new `lib/gaggiuino-live-client.js` keeps one persistent WebSocket session per machine (reused across every poll, respecting the firmware's 3-connection limit) caching `d_sensor_snap`/`d_sys_state` pushes — exposed via `GET /api/machine/live` and merged into the default machine's `GET /api/machine/status` (`pumpFlow`, `weightFlow`, `waterTemperature`, boiler/valve states, thermocouple/pressure fault flags+reasons). That module emits `sensor-snap`/`sys-state` events on a shared bus as an observer seam for a possible future MQTT publisher (not built here). Live-verified against a real machine: entering `BREW_MANUAL` while idle is a silent no-op, so that mode is rejected by `/api/machine/opmode` rather than accepted and silently doing nothing. Closes #597

### Fixed
- **GLP wordmark and subtitle lines in `logo.svg` sat pushed toward the bottom of the banner instead of centered between top and bottom edges.** Closes #593

## [2.23.1] – 2026-08-02

### Fixed
- **Bibliothek and Einstellungen still left large unused width after #585.** That fix only switched `.dialin-grid`/`#settings-view` from `auto-fill` to `auto-fit`, but two hardcoded width caps were missed: `#library-view > .lib-page`'s `max-width:780px` capped the whole library page (not just the card grid), and `#settings-view`'s `minmax(340px,520px)` capped each settings card at 520px regardless of available space. Raised the library page cap to 1400px, switched `.bean-cards` to `auto-fit` for consistency, and changed the settings grid to `minmax(340px,1fr)` so cards actually stretch to fill the window. Closes #589
- **Machine power on/off icon in the mobile sidebar footer wasn't visibly rendering.** `#powerBtn` used the Unicode character `⏻` (U+23FB) directly, which several mobile browser/system fonts don't ship a glyph for — worked fine on desktop, showed as an empty pill on mobile. Replaced with an inline SVG icon (same `.rail-icon` pattern used everywhere else in the app), which inherits the existing green/gray on/off coloring via `currentColor`. Closes #590

## [2.23.0] – 2026-08-02

### Changed
- **Profile create now tries the machine's `POST /api/profile` REST endpoint first, falling back to the existing WebSocket path.** Live-verified against a real machine (build 7889b7d+, #580) before writing any code: the endpoint is create-only — sending an `id` in the body is silently ignored and a fresh id is always minted, duplicate names are accepted without conflict, and a malformed/incomplete body gets a `422` with a plain-text error (e.g. "Profile needs a name and at least one phase"). Since there's no REST update or delete equivalent, `updateProfile`/`deleteProfile` stay WebSocket-only unchanged. Cheaper than a full WS handshake on firmware that has it; older firmware (404 there) keeps working exactly as before via the WebSocket fallback. Closes #580

### Fixed
- **Guided dial-in shot count reset to 5 on every reload instead of remembering the last-picked value.** The `#dialinCount` select only lived in the DOM with a hardcoded `selected="5"` default; `renderDialin()` read it straight from the DOM with no persistence layer. Now persisted to `localStorage` (same pattern as theme/accent) and restored on every render. Closes #584
- **Bezugslog and Einstellungen views left large unused whitespace instead of scaling with window width.** `.dialin-grid` used `grid-template-columns:repeat(auto-fill,...)`, which still reserves empty tracks for few cards, splitting the `1fr` distribution across real and empty tracks — switched to `auto-fit` like the app's other card grids. `#settings-view` was a single-column flex stack with each `.settings-card` hardcoded to `max-width:520px`; now a responsive `auto-fit` grid (340–520px per card) that uses the full available width. Closes #585

## [2.22.0] – 2026-08-02

### Added
- **Auto-sync descaling/backflush maintenance status from newer firmware's native Service Log.** Gaggiuino firmware build 7889b7d+ exposes `GET /api/maintenance` on the machine itself (`lastDescaleTimestamp`/`lastBackflushTimestamp`). GLP now checks this every sync cycle (per configured/enabled machine, properly multi-machine scoped) and, when the machine reports a newer descale/backflush event than last seen, automatically marks GLP's own task done for that machine — backdated to the machine's real timestamp, with a maintenance-log entry noting it was auto-synced, and a small "Auto" tag on the maintenance tile so the status change is never silent. Older firmware without this endpoint is unaffected. Closes #578

### Changed
- **Profile detail read now tries the new `GET /api/profile/:id` REST endpoint first, falling back to the existing WebSocket path.** Same firmware build adds this as a plain REST read (same JSON shape GLP already decodes from the WebSocket path) — cheaper than a full WS handshake for updated firmware, while older firmware (which 404s there) keeps working exactly as before via the WebSocket fallback. Closes #577
- Fixed a latent id-collision bug in `addMaintenanceLogEntry()` (`Date.now()`-only ids could collide when called more than once in the same millisecond) — surfaced by the new multi-machine auto-sync above, which is the first caller that can legitimately do that.

## [2.21.1] – 2026-08-02

### Fixed
- **Bean stock was not deducted when a shot was retroactively assigned to a bean added after the shot was pulled.** `computeBeanRemaining()`/`sumConsumedDoses()` (`lib/services/LibraryService.js`, `public-src/bean-math.js`) scoped consumption to doses at/after the *current* bag's `openedAt`, so a dose whose shot predated the bag's creation was silently excluded from the consumed sum even once correctly annotated with the bean's `beanId`. Now resolves, per dose row, which bag was active at that dose's own shot timestamp (same pattern already used by `calcBeanAgeAtShot`/`_activeFrozenPortionsForBean`), falling back to the oldest bag on record for doses that predate every bag. Closes #576
- **Frozen-portion badge and import-source text overflowed the bean card on narrow (mobile) viewports.** `.lib-frozen-badge` was a non-wrapping flex row (freeze-date text + thaw/edit buttons); `.lib-item-source` and `.flavor-chip` had no overflow handling for long text. Closes #575

## [2.21.0] – 2026-07-29

### Added
- **`POST /api/orders` now persists a client-supplied `beanId`.** glp-order-card#35 started sending a `beanId` field with each order for stable order-to-bean attribution, but the backend silently dropped it. `OrderService.placeOrder()` now resolves the id against the library's actual beans — a stale or fabricated id (deleted bean, or a value from a client with a stale cache) becomes `null` rather than failing order placement, mirroring the card's own name-fallback behavior. The field now flows through `POST /api/orders`'s response, `GET /api/orders` and `GET /api/orders/mine` unchanged. No new UI in this release — this makes the attribution data correct/stable so a future card release can use it. Closes #563

### Changed
- **Ecosystem-audit refactor batch, no behavior change (#548–#555):** `lib/state.js`'s ten machine-specific fields (temp, poll timer, stability, etc.) moved into a new per-machine `MachineRuntimeState` (`lib/machine-runtime-state.js`), separating them from the genuinely global fields that stayed on the singleton (#549). `routes/library.js` split into `routes/library/{beans,milks,grinders,recipes}.js` behind a single shared `express.Router()` (#550). The `lib/data.js` ↔ `LibraryService` require cycle is gone — `LibraryService` now calls `OrderRepository` directly instead of round-tripping through `lib/data.js` (#554). `routes/orders.js`'s domain logic (queue position/ETA math, accept/complete/decline lifecycle) moved into `OrderService`, unit-testable without HTTP round trips (#548). Raw SQL in `routes/backup.js` (trash lookup, four-table wipe) and `routes/maintenance.js` (log delete) moved into the repository layer (#553). `deriveMachineState()`/`isStillWarm()` extracted out of `lib/poll.js` into `lib/machine-state.js` as pure functions (#552). The bean-remaining-quantity calculation duplicated between the backend (`LibraryService.computeBeanRemaining`) and the frontend (`views/library.js`) is now shared via `public-src/bean-math.js` (#551). `test/import-generic.test.js` now runs against real fetched/archived Shopify snapshots instead of hand-written fixtures (#555). Closes #548, #549, #550, #551, #552, #553, #554, #555
- Added the `@vitest/coverage-v8` provider and a CI coverage gate (statements 41.21%/branches 38.37%/functions 33.68%/lines 43.87%, just below the measured baseline) so coverage regressions actually fail CI instead of only reporting a number nobody checks; local `npm test` stays coverage-free. Closes #556
- `CONTRIBUTING.md`'s code-notes table corrected to the current architecture: Vite build (not a Vite-less single file), `better-sqlite3` for shot data (not JSON-only storage), 6 UI languages (not 5), and the version source (`lib/constants.js`, not `server.js`). Closes #557

## [2.20.1] – 2026-07-28

### Fixed
- **`GET /api/orders/mine` did not verify identity — any authenticated non-admin user could read another household member's order history, including free-text notes, by passing their (non-secret) HA user ID as a query parameter.** The route now prefers the HA-proxy-verified `x-glp-ha-user-id` header, mirroring the precedence `POST /api/orders` already used; the query parameter remains only as a fallback for direct-port mode, where there is no proxy to set the header. Affects installations with the Order feature enabled and more than one HA user. Closes #547

### Changed
- `DOCS.md`/`DOCS.de.md`: new paragraph in the trust-model section spelling out that port 8099 is open by default — even for Ingress-only users — and that an open port removes the token as a meaningful boundary on the LAN; includes how to close it (Settings → Add-ons → GLP → Configuration → Network). No behavior change; the port default itself is unchanged (see #546, investigated and declined this round — changing it to opt-in would silently break direct-port/PWA access on any install that never touched the Network settings UI, since Home Assistant Supervisor only persists a port override when a user explicitly saves one).
- `config.yaml`: corrected a stale comment that attributed the `hassio_api` grant to a Supervisor-token verification check on `/api/token` — that check was removed in #534. No functional change.

### Dependencies
- `express-rate-limit` 8.6.0 → 8.6.1 (patch, no known CVE)
- `playwright` (dev) 1.61.1 → 1.62.0

## [2.20.0] – 2026-07-27

### Added
- **New backend endpoint `POST /api/preheat/ready-by`** lets a caller set a target wall-clock "ready by" time (`{ targetAt: epoch-ms | null }`); `lib/preheat.js` computes `plannedSwitchOnAt = targetAt - preheat_time` and persists it alongside the existing `switchOnAt`/`switchOffAt` state. The existing 30s preheat watcher now also checks this target and turns the configured switch on via the same `callHaService('switch', 'turn_on', ...)` path `/api/switch/toggle` already uses, once the planned time is reached and the machine is off — one-shot, no re-fire. Rejects (400) an attempt to set a target when `switch_entity`/the HA token isn't configured, so a target that could never be fulfilled doesn't silently no-op later. `GET /api/preheat` and the new route now share one response builder so both expose `readyByTargetAt`/`plannedSwitchOnAt`. **Backend capability only** — this release does not include a UI to set the target. It becomes end-user-usable once the companion HA-integration service (glp-integration v1.22.0) and Lovelace-card control (glp-lovelace-card v2.17.0) ship. Closes #541

### Fixed
- **Two overlapping-request races on shared UI state could clobber it with stale data.** `loadMachineProfileList()` (`views/library-profile-editor.js`) fires unawaited from several init/machine-switch call sites while also being awaited elsewhere; an overlapping call could resolve out of order and overwrite `S.machineProfiles` with an older response. `_sendUpdatedProfile()` (`views/profile-dialin-wizard.js`) had the same shape on the shared dial-in session object, reachable via a double-click on the accept/override buttons. Both now use a monotonic request-token guard so only the still-current call writes state when its response lands; this also let the two `eslint-disable-next-line require-atomic-updates` suppressions at these sites be removed, since the guard resolves the underlying race honestly instead of just silencing the linter. Closes #521
- **Mobile sidebar drawer (shot list) could be covered by the fixed bottom-nav bar.** `#shots`, the shot list's actual scroll container, had no `padding-bottom` reserving space for `#bottom-nav` — the same problem `#main` already solves. Added the equivalent padding to `#shots`, plus a safety-net `padding-bottom` on `#sidebar.sidebar-drawer-mode`. Closes #540

## [2.19.3] – 2026-07-27

### Fixed
- **Coffee Library sometimes stayed empty for the rest of the session, and the Analytics machine-comparison card sometimes never appeared for returning users with multiple machines — both were render races against late-loading data, not missing data.** `loadLibrary()` (`views/library.js`) fires unawaited during startup; if the user switched to Library before the fetch resolved, `switchMode('library')` (`mode.js`) had already rendered the bean/grinder lists off the still-empty default, and nothing re-rendered them once the data actually arrived. Fix: `loadLibrary()` now re-renders the bean/grinder lists itself when its fetch completes. Separately, `loadMachines()` (`components/machines-settings.js`) only re-triggered the Analytics refresh (`applyActiveMachineChange()`) when no active machine was set yet at load time — a returning session with a persisted `activeMachineId` (the common case) never got that refresh, so `#machineComparisonCard` stayed hidden once the machine list actually loaded. Fix: call `applyActiveMachineChange()` unconditionally; it's idempotent. Both covered by new regression tests (`test/library-load-render-race.test.js`, `test/machines-load-analytics-race.test.js`). This also resolves the sporadic `flavor-wheel.png`/`analytics-machines.png` screenshot failures noted as a known issue in v2.19.2 — same root cause, not a seed/data gap. Closes #526

## [2.19.2] – 2026-07-27

### Fixed
- **Direct-port access and the installable PWA were completely broken since v2.19.1 — `/api/token` now serves any caller that can reach the port again.** Three changes combined into a break none of them caused alone: before #276, `/api/token` served LAN clients and the PWA on `http://<host>:8099` cached the token it got in `localStorage`; #276 restricted the endpoint to HA-internal callers, which went unnoticed because the cached token kept working (the server token is stable, read from a file, never regenerated); #524 then stopped reading that cache and actively deleted it, leaving the PWA with no token and no way to obtain one — the endpoint refused LAN callers and the UI has no token input, so every API call returned 401. `/api/token` (`routes/system.js`) now hands the token to any caller that can reach the port, rate-limited to 10 requests/minute per source address; the Supervisor-IP check and the Supervisor-Bearer-token fallback are both gone with it, since they existed only to let HA-internal callers past the restriction that broke this. Deliberately does **not** revert #524: the client still fetches a fresh token on each load rather than caching it in the browser, so the CodeQL clear-text-storage fix from v2.19.1 stays in effect. Trade-off, accepted knowingly for a home LAN: reachability of port 8099 is now the actual security boundary, and token auth is no longer a second boundary behind it — `DOCS.md`/`DOCS.de.md` state this plainly. Closes #533

### Known issue
- Two README screenshots (`analytics-machines.png`, `flavor-wheel.png`) are still stale as of this release, unchanged from #526.

## [2.19.1] – 2026-07-26

### Security
- **The GLP API token is no longer persisted to `localStorage`, and any existing token there is removed automatically on next load.** CodeQL flagged `js/clear-text-storage-of-sensitive-data` at `api.js:17`. Tracing the token-acquisition path showed ingress requests are authorized purely by Supervisor IP + `X-Ingress-Path` (`server.js` `isIngressRequest()`), never by a client-held token, so `initToken()` fetches a fresh token from `/api/token` on every load regardless of any client-side cache — the `localStorage` copy was a pure round-trip optimization with no legitimate flow depending on it. The token now lives only in memory (`S.glpToken`) and is refetched each load; a stale token already sitting in a browser's `localStorage` from a previous version is cleared on the next page load. Closes #522

### Changed
- **`scripts/dev-stats.mjs`'s repo-history scope is now genuinely branch-independent, not just intended to be.** The first attempt at this (measuring `--remotes=origin` instead of the checked-out `HEAD`) shipped with an unquoted `--format=%(refname)` argument passed through `execSync`'s `/bin/sh`; the parentheses aborted the shell before git ran, the resulting throw landed in the same catch used for "no origin refs," and the scope silently degraded back to `HEAD` — so the fix never actually took effect, and a run from a release worktree still undercounted (caught during this release: 621 vs. the published 655). The follow-up drops the format string entirely (`for-each-ref --count=1 <pattern>` needs none — empty output already means "no such refs"), makes the catch warn on stderr instead of swallowing silently, and adds two tests against a real temporary git repo, verified to fail against the old implementation. `DEVELOPMENT.md` numbers in this release reflect the corrected, working scope. Closes #527, #529
- **Added an ESLint 10 flat-config CI gate and a `scripts/release-check.mjs` sanity script for releases.** `npm run lint` is now wired into CI after `npm ci` and before `build`, with Node/browser/vitest globals split by path glob; baseline lint cleanup was mechanical fixes plus a few narrowly justified inline disables, no behavior change. ESLint 10 rather than 9 because 9's dependency tree carries a transitive high-severity DoS advisory (`brace-expansion`) that's only fixed in 10 — the flat-config API is identical between the two. `release-check.mjs` is a read-only, no-network script for manual release use, checking version-file consistency, the CHANGELOG heading, screenshot/dev-stats freshness, and DOCS.md/DOCS.de.md heading parity. Closes #519
- Refreshed README screenshots and dev-stats as part of wiring up the new release gate. Closes #523

### Known issue
- Two README screenshots (`analytics-machines.png`, `flavor-wheel.png`) are stale as of this release — the underlying UI elements don't render against the current seed data, tracked as a possible real UI bug rather than a screenshot-script problem. See #526.

## [2.19.0] – 2026-07-26

### Removed
- **Dropped the in-app add-on self-update button entirely, reverting the unreleased #514/#515 fix rather than shipping it.** #514/#515 fixed a 403 on `POST /api/update` by granting the add-on `hassio_role: manager` in `config.yaml`. Revisiting that trade-off before release: `manager` isn't a narrow grant — per the Supervisor's role regex it also covers `/backups*`, `/core/*`, `/host/*`, `/os/*` and `/supervisor/*`, not just `/addons/*` — for a button whose functionality Home Assistant already provides natively via its own per-add-on Supervisor update entity (`update.<slug>_glp_update`), which never touches this app's own token or permissions. Kept the redundant, more-privileged in-app path only reduces security for no real gain, so it's removed instead: `config.yaml` no longer sets `hassio_role` (`hassio_api: true` stays — still needed for the harmless `GET http://supervisor/info` token-verification check, which is in the Supervisor's `api_bypass` allowlist and needs no elevated role); `routes/system.js` no longer exposes `POST /api/update`; the update-available banner's "Install now" button is gone from the web UI, replaced with a note that updates run through the HA Add-on Store (`GET /api/version` and the banner itself are unaffected — still shows when a newer version is out). Companion change in glp-integration (mxkissnr/glp-integration#54, mxkissnr/glp-integration#55) removes the update entity's install capability, keeping it as a read-only version display. Closes #516, supersedes #514/#515 (neither ever released).

## [2.18.2] – 2026-07-26

### Fixed
- **Mobile shot search no longer jumps to a shot's detail view when the on-screen keyboard opens.** Focusing `#shotSearch` opens the mobile virtual keyboard, which on Android Chrome (and other mobile browsers) fires a `window` `resize` event because viewport *height* shrinks — width stays the same. `updateMobileShotSidebarVisibility()` treated that resize like any other and force-closed the open burger drawer, swapping to the full-screen shot-detail view before the user could type. The resize listener in `main.js` now only re-evaluates mobile sidebar visibility when `window.innerWidth` actually changes, so real breakpoint-relevant resizes (device rotation, desktop window drag across 768px) still work exactly as before. Closes #511
- **Chart.js, ECharts, topojson-client and QRCode are now vendored as real npm dependencies instead of loaded from `cdn.jsdelivr.net`.** Follow-up to the 2026-07-12 security audit finding that Chart.js was pulled in fully unpinned via a CDN `<script>` tag, with CSP `script-src` allowlisting all of `cdn.jsdelivr.net`. All four libraries are now consumed through ES imports and bundled by Vite; CSP `script-src` is tightened to `'self'` only. `echarts` is deliberately pinned to `6.1.0` rather than the previously-loaded `5.6.0` after finding it fixes a moderate XSS advisory (GHSA-fgmj-fm8m-jvvx) affecting versions before 6.1.0 — not exploitable via this app's actual usage, but no reason to newly ship a flagged version in a security-hardening change. `npm audit`: 0 vulnerabilities. Closes #509

## [2.18.1] – 2026-07-25

### Fixed
- **Resolved two npm audit findings via patch-level lockfile bumps: body-parser DoS ([GHSA-v422-hmwv-36x6](https://github.com/advisories/GHSA-v422-hmwv-36x6)) and js-yaml ReDoS ([GHSA-pm4m-ph32-ghv5](https://github.com/advisories/GHSA-pm4m-ph32-ghv5)).** `js-yaml` 5.2.1 → 5.2.2, `body-parser` 2.2.2 → 2.3.0 (transitive via express, within express's existing `^2.2.1` range). No `package.json` range changes, `package-lock.json` only. `npm audit` now reports 0 vulnerabilities (was 1 low + 1 high). No functional or behavioral change; full test suite (675/675 tests, 58/58 files) verified green before and after.

## [2.18.0] – 2026-07-25

### Added
- **Beans can now be tagged as speciality or normal.** New optional `category` field (`speciality` | `normal`, defaults to `normal`) on the bean model, set manually via a dropdown in the bean form — mirrors the existing `species` field's pattern. No auto-classification: the user decides. Exposed on `/api/orders/active-beans` and `/api/library/beans-info` so the order card can group its bean list by category (see mxkissnr/glp-order-card#36 for the follow-up UI). Closes #505

## [2.17.0] – 2026-07-24

### Added
- **Shots can now record which frozen bean portion was used — or explicitly "not frozen."** When the selected bean's active bag has unthawed frozen portions available at the shot's timestamp, the annotation panel shows a pill row (mirroring the existing drink/milk-type pattern): one pill per frozen portion plus an explicit "not frozen" pill — "not frozen" is always offered alongside the frozen batches so it's a deliberate choice, not just the absence of one. Choices are resolved against the bag active at the shot's own timestamp, matching how roast-date prefill already works.
- **Saving or changing the frozen-portion choice automatically adjusts the library's remaining count** for that portion — decremented on pick, reversed on un-pick or when switching to a different portion/bean — reusing the existing adjust-frozen-portion endpoint (mirrors the existing milk-deduction pattern). Re-saving the same choice never double-counts.
- **A small ❄ badge now appears in the shot list** next to any shot whose annotation references a frozen portion.
- This is additive UI/data on top of the frozen-portion tracking shipped in v2.14.0/v2.15.0 (frozen portion counts, per-portion thaw, freshness-badge exemption for frozen time). Closes #502

## [2.16.5] – 2026-07-24

### Fixed
- **Generic Shopify import now represents both components of a blend, not just the first.** `scanOriginWrapperFields()` picked each field's value first-match-wins across the whole document, so a page with multiple `.origin-content` blocks (one per blend component, e.g. `shop.squaremilecoffee.com/products/red-brick`, a 50/50 Costa Rica / Colombia blend) only ever surfaced the first-listed component (Costa Rica/Catuaí/White Honey/Micepa Micromill) and silently dropped the second (Colombia/Caturra,Colombia,Typica/Washed/58 Smallholders). The scanner now scopes each field to its own `.origin-content` block and joins distinct values with " / " before origin-code extraction, so both blend origins (CR + CO) come through correctly. Closes #498
- **Generic Shopify import now also extracts brew temperature/time/ratio when the shop renders them as a plain bullet list.** `extractEspressoBrewGuide()` (#433) only recognized a `<details>` In/Out/Time/Ratio/Temp block; some shops instead render a "RECIPE DETAILS" section as plain bullets ("• Brew temperature: 201ºF-202ºF/94ºC-94.5ºC", "• Brew time: 28-32 sec", "• Brew Ratio: 1:2"). Added a fallback scanner for this shape, extracting the Celsius half of the dual-unit temperature line. Both found and verified live against the real page. Closes #499

## [2.16.4] – 2026-07-24

### Fixed
- **Generic Shopify import now also picks up flavor notes rendered as a single all-caps, slash-separated line.** Follow-up to #492/#493: after the custom-shopify enrichment root-cause fix, Herkunft/Variety/Process/Producer/Region all populate correctly for `shop.squaremilecoffee.com`, but tasting notes stayed empty even though the page clearly shows "RED APPLE / TOFFEE / CHOCOLATE / HAZELNUT" — verified live. That shop's theme renders tasting notes in a `<h5 class="additional-info">` element as one all-caps line separated by `/`, a different shape than the existing comma-separated `<h4>` subtitle scanner (#423) covers. Added a dedicated scanner for it, title-cased on extraction, merged alongside (not overwriting) any JSON-derived flavors. Closes #495

## [2.16.3] – 2026-07-24

### Fixed
- **Found the actual root cause of the "Square Mile import stays empty" saga (#480, #483, #486, #489): a domain registered under Quellen as a custom Shopify source never ran HTML enrichment at all.** Confirmed live via the #490 `?debug=1` diagnostic — a real import of `shop.squaremilecoffee.com` took `importMethod: "custom-shopify"`, not `"generic-shopify"`, because that domain had been registered under the app's own "Quellen" UI as a custom Shopify source. That routes through a completely different branch in `routes/import.js` ("1. Registry match") than the automatic generic-Shopify fallback ("2."), and the custom-shopify branch never called `needsHtmlEnrich`/`enrichGenericBeanFromHtml` — not even before this round's fixes existed. Every fix shipped earlier this round (#481, #484, #486, #490) was correct but irrelevant, since the code path that import actually took was never touched by any of them. The enrichment step is now extracted into a shared `tryHtmlEnrich()` helper, called from both the custom-shopify branch and the generic-shopify fallback, so a domain added under Quellen gets the same process/variety/producer/region enrichment as an unregistered one. Closes #492

## [2.16.2] – 2026-07-24

### Added
- **Opt-in `?debug=1` diagnostic on `GET /api/import/url`.** Continuation of #480/#483/#486 — after the browser-cache fix (#486) confirmed the request genuinely reaches the server fresh, process/variety/producer/region still stay empty for a specific real-world URL on one self-hosted instance, and the add-on's own logs (including #481/#484's `debugLog` output) proved undiagnosable in practice: they never appeared despite `debug_logging` confirmed enabled and the add-on fully restarted. Passing `?debug=1` now attaches a `_debug` object to the response itself — HTML fetch status/length, whether `origin-wrapper`/`origin-title`/`details-content` markers were present in the raw fetched HTML, which fields the enrichment scanner actually changed, or the fetch error if it failed — visible directly in the browser's Network tab response body, sidestepping add-on log visibility entirely. Opt-in only; the default response is unchanged. Closes #489

## [2.16.1] – 2026-07-24

### Fixed
- **Root-caused the "Square Mile import stays empty no matter what" saga (#480, #483): `GET /api/import/url` never sent cache-control headers.** Since the route is a plain GET keyed by the target URL as a query string, browsers cached it — every re-import of the same product URL was silently served the stale cached response, straight from the browser, bypassing the server entirely regardless of server-side fixes, restarts, or add-on version. Confirmed live via DevTools Network tab: 304, "from cache", zero corresponding server-side log line even with #484's debug logging on. This is why v2.15.1/v2.15.2/v2.16.0's fixes and the new debug logging never showed any observable effect on this URL. The route now sends `Cache-Control: no-store` on every response — an import must always hit the network fresh. Closes #486

## [2.16.0] – 2026-07-24

### Added
- **New add-on option `debug_logging` for verbose diagnostic logging.** A general-purpose debug switch on the add-on's own Home Assistant configuration page (`config.yaml`, same pattern as `enable_orders`), off by default so normal operation is never spammed. `isDebugLoggingEnabled()`/`debugLog()` (`lib/data.js`) let any code path add fine-grained tracing without a code change to turn it on later. First concrete use: the generic-Shopify import flow (`routes/import.js`) now logs each step when enabled — JSON fetch status/size, which fields the JSON alone populated, whether HTML enrichment is needed, the HTML fetch status/size, and which fields enrichment actually changed. Added after the #481 failure-only log never fired on a real silent-import failure, so the next occurrence needs this finer trace to tell whether the HTML fetch is even reached and why. Closes #483

## [2.15.2] – 2026-07-23

### Fixed
- **Generic-Shopify import's HTML-enrichment fetch now logs why it failed instead of silently swallowing the error.** The second request in the generic-Shopify import path (fetching the product page HTML to fill in process/variety/producer/region when the JSON left them empty) discarded any failure with no trace, so a report of "the JSON fields came through but the HTML-enrichment ones stayed empty" was undiagnosable — the same request run directly from a dev machine worked fine, pointing to something environment/network-specific on the failing side. The catch now logs a warning via the existing `log()` helper (`lib/helpers.js`) with the shop host and error message. Purely diagnostic — no change to import behavior or output. Closes #480

## [2.15.1] – 2026-07-23

### Fixed
- **Bean roast-freshness badge no longer discounted by frozen time it never applied to.** `adjustedRoastAgeDays()` (added in 2.15.0) subtracted a bag's total frozen-portion time from the single freshness figure shown on the bean card — but that badge represents the whole bag, including any coffee that was never frozen and keeps aging normally. Freezing 20g of a 500g bag doesn't pause the clock on the other 480g still in daily use; the badge was nonetheless understating that portion's real age. The bag badge now always shows plain, unadjusted `roastAgeDays()`. Each frozen portion instead tracks its own effective age (`frozenPortionAgeDays`) — accruing normally up to freeze time, holding flat while frozen, resuming from thaw time — shown in that portion's own tooltip rather than folded into the bag-wide badge. Closes #477

## [2.15.0] – 2026-07-23

### Added
- **Frozen portions now thaw one at a time instead of closing out the whole batch.** `POST /api/library/bean/:id/thaw-portion` decrements a frozen portion's `remainingCount` by 1 (or an explicit count) instead of always stamping the whole entry as thawed — a single 18.5g vacuum-sealed portion can now be pulled from a 20-portion batch before a shot, leaving the rest paused/frozen. `thawedAt` is only set once `remainingCount` reaches 0. `freeze-portions` also now accepts a client-supplied `frozenAt` instead of always using "now", so a portion can be logged retroactively with a past freeze date. A new `POST /api/library/bean/:id/adjust-frozen-portion` route corrects a portion's `remainingCount`/`portionWeight_g`/`frozenAt` after the fact — raising `remainingCount` back above 0 re-opens an already-thawed batch. Frozen badges now also show the year and the remaining/total count while still frozen. Closes #472, #473
- **Bean roast date, new-bag roast date, and grinder purchase date use native date pickers.** These fields switch from free-text "TT.MM.JJJJ" inputs to `<input type="date">`, giving every platform's built-in calendar widget (including a "today" shortcut) instead of manual typing; existing DD.MM.YYYY entries keep parsing correctly alongside the new ISO format. Closes #472, #473

### Fixed
- **Generic Shopify import now also reads `.origin-title`/`.origin-wrapper` markup**, in addition to the existing `<details>`-accordion scanner, so themes like shop.squaremilecoffee.com's (which render process/variety/producer/region as `<h5 class="origin-title">` + sibling `<p>` pairs with no `<details>` on the page at all) no longer import with those fields left empty. The `<details>` scanner still wins when both find a value. Closes #471

## [2.14.0] – 2026-07-23

### Added
- **Bean filter for the shot history sidebar.** Clicking a bean name in the Library now sets a structured filter (`S.beanFilter`, `sidebar.js`) that narrows the shot list to that bean's shots, shown as a clearable indicator above the list — ANDed with the existing free-text search rather than replacing it, the same way the machine filter already sits alongside search instead of competing with it. Matching goes through `resolveBeanForAnnotation()` first (the same beanId-with-name-fallback logic the header recipe card already uses) so shots predating `beanId`, or belonging to a bean since renamed, still match correctly; only when no library bean resolves at all does it fall back to a raw case-insensitive name comparison against the filtered bean's own name. Closes #466
- **Frozen/single-dose portion tracking on bean bags.** A bag can now have one or more portions moved into a dated frozen pool (`frozenPortions[]`, `POST /api/library/bean/:id/freeze-portions`) — grams and a portion count, still counted in the bag's `stock_g` and unaffected by freezing, since nothing is actually consumed. While a portion is frozen its share of the bag's roast-age clock is paused: `adjustedRoastAgeDays()` (`public-src/utils.js`) subtracts the accumulated frozen duration from the raw `roastAgeDays()` figure, so the freshness badge reflects genuine time-since-roast minus time spent below freezing. An explicit thaw action (`POST /api/library/bean/:id/thaw-portion`) stamps `thawedAt` and resumes aging for that portion from then on; thawed portions stay in the bag's history for an audit trail instead of being removed. Server-side sanitization (`sanitizeFrozenPortions()`, `lib/sanitize-bean.js`) caps portion count/weight to plausible single-bag ranges and drops malformed entries, mirroring how the other bean-field sanitizers already bound their inputs. Closes #466
- **README/DOCS clarification: a machine's `type` selects the firmware adapter, not the physical brand.** Documented that `type: gaggiuino` / `type: gaggimate` picks which WebSocket/REST adapter GLP talks to — it does not itself imply anything about the physical espresso machine's manufacturer — to head off confusion now that GaggiMate support exists alongside Gaggiuino. Closes #466

## [2.13.5] – 2026-07-22

### Fixed
- **Topbar status dot/hostname kept showing the default machine after switching to another one.** `GET /api/status` always described `getMachineUrl(opts)` (the default machine) with no way to scope it, and `applyActiveMachineChange()` (`public-src/components/machines-settings.js`) never re-triggered a status refresh on switch — so `#railStatusDot`/`#railMachineName` stayed on whichever machine was active at page load, even past the next scheduled 30s poll, since that poll hit the same unscoped endpoint. `/api/status` now accepts an optional `?machineId=`; for a non-default machine it runs a live reachability probe through the same `adapter.getStatus()` plumbing `/api/machines/:id/test` already uses and returns that machine's own `machineHostname`/`lastSync`/`lastSyncError`/`machineReachable` instead of the default machine's — omitting the param (or passing the default machine's own id) is byte-for-byte unchanged, so the unparameterized pollers other callers rely on are unaffected. `updateStatus()` (`public-src/components/status.js`) takes an optional machine id and forwards it as that query param; `applyActiveMachineChange()` now calls it with the newly active machine right after a switch instead of waiting on the next poll. The "All machines" switcher value is treated as the default machine, mirroring the same convention `views/live.js` and `views/maintenance.js` already use for it. Closes #464

## [2.13.4] – 2026-07-22

### Fixed
- **Share-card PNG generator's visual language brought in line with the current app design.** `generateShareCard()` (`lib/card.js`) predated the shell/verdict redesign (#398, #402, #411) and still looked like the old app: the score ring was a thin `lineWidth:5` rounded-cap stroke instead of the app's `.verdict-ring` filled-donut proportions (now `lineWidth` ≈10% of the ring's diameter, `lineCap:'butt'`); the bottom stat area was one bordered panel with internal divider lines instead of individual cards (now a grid of flat, borderless `roundRect` tiles with gaps, mirroring `.recipe-card`/`.process-card`); four near-duplicate chip-drawing call sites (origin chip, phase-duration chips, legend chips, footer pill) each invented their own radius, some full-pill — consolidated into one `drawChip()` helper sharing a single `CHIP_R` constant matching the app's squarish 8px `--radius` token; and the header band kept a 1px bottom hairline the live `#content-topbar` no longer has, now removed. A duplicated headline-truncation loop was also deduped into one `truncateText()` helper. Purely visual — chart series/axis scaling, theme/accent plumbing, and typography are untouched. Closes #463

## [2.13.3] – 2026-07-22

### Fixed
- **Redundant mobile back-arrow removed from the shot-detail topbar.** `#mobileBackBtn` and the burger-drawer button (`#mobileDrawerBtn`) both led to the identical `#sidebar` shot list via different mechanics — a full-screen subview swap vs. a transient overlay — left over from before #431 made the burger drawer the canonical way to reach the list. The now-dead `S.mobileShotSubview` list/detail toggle machinery (`setMobileShotSubview()`, and the branching it drove inside `updateMobileShotSidebarVisibility()`) is gone too; the burger drawer is untouched and remains the only way to reach the shot list on mobile. Closes #461
- **Share card ignored the active accent/theme, and its chart axes didn't match the live chart.** `lib/card.js`'s color palette was a hardcoded snapshot of only the default dark theme + amber accent, so anyone on one of the other 5 accent themes or light mode got a card that visually didn't match their actual UI. The palette is now built from `accent`/`theme` query params (`routes/shots.js` → `generateShareCard()`) that the frontend now sends based on the page's own `data-accent`/`data-theme` (`shareCard()` in `public-src/views/shots/index.js`); omitting both (old cached/bookmarked card links) keeps the exact historic default look. Separately, the card's chart drew weight and temperature on two independent, incompatible scales (weight auto-scaled to its own max, temperature compressed into a narrow band around its mean) instead of sharing one right-hand axis like the live chart does — the card now uses the same `0..tempMaxScale` formula (`Math.ceil(max temp + 5) || 100`) as `index.js`'s own chart, so both lines land in the same place on the card as they do in the app. The legend's "Ziel Temp" label is now "Ziel Temperatur", matching the live chart's own i18n string. Closes #462

## [2.13.2] – 2026-07-22

### Fixed
- **Shot-detail header action buttons (CSV / .shot / Profil / Teilen) no longer visibly misaligned.** `.card-fmt-wrap` — the extra wrapper `#shareCardBtn` needs so its dropdown menu (`.card-fmt-menu`) can be positioned relative to it — was `display: inline-block` with no height normalization, so in the flex action row its box didn't collapse to exactly the button's height like the three bare sibling `<button>`s did. Now `inline-flex` so it hugs the "Teilen" button's exact box; the dropdown menu (already `position: absolute`) is unaffected.
- **Chart shrank instead of growing on small phones.** `.chart-container`/`.live-chart-container` height dropped to a flat 240px at ≤480px width — literally half the 480px desktop height, the opposite of adaptive — a tradeoff from #194 to leave room for the annotation panel below, never revisited. Heights are now `clamp()`ed to a viewport-relative range with a sane floor (480px desktop; `clamp(300px, 50vh, 400px)` ≤768px; `clamp(280px, 42vh, 360px)` ≤480px) so the chart actually gets more room on taller phones instead of a fixed shrink, while the floor keeps it usable on the smallest screens. The annotation panel sits below in normal document flow inside `#main`'s existing scroll container, so it's unaffected either way. Closes #459

## [2.13.1] – 2026-07-22

### Fixed
- **#456 correction: a bean deleted and reimported under the same name now correctly recovers its old shots' consumption again.** The just-shipped #456 fix made `computeBeanRemaining()` trust a dose row's `beanId` exclusively whenever it was set, with no name fallback at all — which actually contradicted the original design goal ("matching over a stable id instead of name, so identity survives a delete+reimport"): a *future* delete+reimport under the same name would have reset that bean's consumption to 0 again, reproducing the exact bug #456 was meant to fix. It only looked fixed for the original incident because of a lucky backfill-timing coincidence. Corrected: a dose row's `beanId` is now trusted exclusively only when it still resolves to *some* currently-existing bean (checked against the full beans list, now threaded through `computeBeanRemaining`'s call sites) — a row whose bean was genuinely deleted falls back to name matching, recovering its consumption onto a reimported bean of the same name, while a row whose `beanId` points at a different, still-existing bean is never miscounted toward a same-named bean it doesn't belong to. `resolveBeanForAnnotation()`'s advisory matching already worked this way and is unaffected. Closes remaining scope of #456.

## [2.13.0] – 2026-07-22

### Added
- **Verdict header shows a hint when the score was weighed against the bean's own brew target.** Since #450, a shot's temperature/ratio score targets the coffee bean's own `brewTempC`/`brewRatio` recommendation from the Library instead of the generic fixed band, when set — but the score percentage just silently changed with no way to tell why. A small target-icon badge (native tooltip: "Scored against this bean's own brew target") now appears next to the verdict headline whenever that happened for the shot being viewed. The shot's own recorded target-temperature curve still takes priority over the bean's recommendation and never triggers the hint. `calcShotScore()` (`lib/score.js`) gained a `calcShotScoreDetail()` sibling that also returns this flag — the plain-number `calcShotScore()` is unchanged for its many existing callers.

## [2.12.2] – 2026-07-22

### Fixed
- **Shots stopped counting toward a bean's consumption after the bean was deleted and reimported.** Every place that attributed a shot to a bean matched `annotation.coffee` (a free-text name string) against the library's `bean.name`, case-insensitively — including consumption math, scoring, grinder-wear, and dial-in suggestions. A bean deleted and reimported under the same name gets a fresh `id`/bag, but historical shots still only carried the old name text, so they silently stopped being attributed to the "new" bean object (found in production: two 37g-dose shots dropped out of a bean's remaining-stock math this way). Shots now also record a stable `beanId` (set from the annotation panel's bean select, quick-clone, and the dial-in wizard) which is preferred everywhere a shot is matched to a bean, with the free-text name kept as a fallback for annotations saved before this change and as an unchanged display/export value. A one-time startup migration backfills `beanId` on existing annotations whose name currently matches exactly one bean, unambiguously; anything ambiguous is left on the name-matching fallback rather than guessed. Closes #456

## [2.12.1] – 2026-07-22

### Fixed
- **Mobile Shots tab now opens straight to the last shot's detail, not the shot list.** `S.mobileShotSubview` was never initialized, so it defaulted to `undefined` on a fresh page load — `updateMobileShotSidebarVisibility()` treats anything other than `'detail'` as "show the list", which contradicted the #431 intent ("Shots opens the shot detail directly"). Now defaults to `'detail'`, and the `btnShots` bottom-nav handler force-sets it too (mirroring `goToShot()`), so both first load and every subsequent tap land on the shot. Desktop is unaffected (always shows both panes). Closes #454
- **Shot photo thumbnail enlarged** from 48px to 88px in the annotation panel for better visibility; still opens the fullscreen lightbox on click. Closes #454
- **Shopify bean import: variant size no longer trusts the unreliable `weight` field.** Verified live against sproutcoffeeroasters.art/products/flower-power: the merchant's Shopify catalog reports `weight: 266` for every "Espresso" variant regardless of whether its own option label says "250g" or "1KG" — so the 250g package imported as 266g, and because `weight` was also part of the size-variant dedup key, the mispriced 1KG option silently collapsed into the 250g one and never appeared in the picker at all. `distinctSizeVariants()` (`routes/import.js`) now parses grams from the variant's own option label (e.g. "250g", "1kg") first, falling back to the raw `weight` field only when no such label is parseable. Closes #455

## [2.12.0] – 2026-07-22

### Added
- **Shot score weighs temperature/ratio against the bean's own brew recommendation, when set.** `calcShotScore()` used to always score temperature accuracy and dose:yield ratio against generic fixed bands (90–96 °C, 1:1.8–1:2.5) unless the shot itself carried a recorded target-temperature curve. Now, when the shot's coffee (`annotation.coffee`) matches a library bean with its own `brewTempC`/`brewRatio` recommendation set, that becomes the target instead of the generic band — the shot's own target curve still wins when present. A bean with neither field set scores identically to before. Closes #450
- **Brew Guide accordions with multiple recipes (e.g. "Espresso" + "Milky Espresso") can import the extra ones as Library Recipes.** The generic Shopify import's Brew Guide parser used to keep only one block (for the bean's own `brewTempC`/`brewTimeS`/`brewRatio`) and silently discard any others. The bean import dialog now shows each discarded block as an opt-in checkbox (checked by default); saving the bean also creates a Recipe entry (dose, yield, time, water temperature, linked to the bean) for whichever stay checked. Ground-truthed against a real Sprout Coffee Roasters Brew Guide (Espresso + Milky Espresso blocks). Pour-Over-style guides (different key vocabulary, numbered pour schedule) are out of scope for this round. Closes #451

## [2.11.0] – 2026-07-22

### Fixed
- **Mobile burger drawer could show a stale shot list, missing the just-finished shot.** `openShotDrawer()` only toggled the drawer's visibility and relied entirely on the 30s `updateStatus()` background poll to keep `S.shots` current — if the tab was backgrounded/throttled when a shot finished, or the drawer was opened right after reopening the app, the newest shot could be missing until the next poll tick. The drawer now triggers a `loadData()` refresh on open. Closes #446
- **Topbar active-machine name never displayed once a shot was selected.** The `#railMachineName` (top-left, multi-machine installs) update in `status.js` was bundled into the same `!S.primaryShotId` guard meant only to protect `machineSubtitle` (#344) from being clobbered by the periodic poll. Since mobile now opens straight into shot detail (#431), a shot is almost always selected, so the guard left `railMachineName` permanently blank in practice. It now always reflects the active machine's hostname regardless of shot selection. Closes #447

### Added
- **Shot photo thumbnail in the shot-detail header.** The bean/shot photo (already uploadable via the annotation panel) now also shows as a small round thumbnail next to the machine/freshness line in the shot title row, filling space that was empty on mobile. Clicking it opens the same fullscreen lightbox as the annotation panel's photo. Closes #448

## [2.10.0] – 2026-07-21

### Added
- **Configurable mobile bottom navigation.** Choose which 4 destinations show up as the main mobile bottom-nav icons via a new "Mobile Navigationsleiste" section in Settings (checkbox to show/hide + up/down reorder arrows, no drag-and-drop). `Shots` is pinned as a mandatory, always-first slot since it's the primary mobile screen; the checkbox for a 5th main-bar slot disables itself once 4 are picked rather than silently evicting an earlier choice. Anything left unchecked falls into the "Mehr" overflow sheet automatically. Existing capability gates (Live only shown once the machine reports power-on, Bestellungen only when Orders is enabled) still apply on top of the user's picks — a gated-off destination never appears even if selected for the main bar. The selection persists client-side only (`localStorage` key `glp_bottom_nav_config`), with a parse-with-fallback that reproduces today's exact fixed set (main bar: Shots, Live, Bibliothek, Statistiken; Mehr: Bezugslog, Wartung, Bestellungen, Einstellungen) whenever the stored value is missing or corrupted. Desktop topbar is unaffected — mobile-only, by design. Also fixes a latent bug caught during the round: the bottom nav's active-state highlighting used to hardcode which ids live in the "Mehr" sheet, so it could highlight the wrong tab once destinations moved between the main bar and the sheet; it's now decided by DOM containment (`#moreSheet.contains(activeButton)`) and stays correct regardless of the user's configuration. Closes #443

## [2.9.0] – 2026-07-21

### Fixed
- **Collapsible month-group accordion restored in the shot sidebar.** The #412/#426 hybrid-grouping redesign gave the sidebar day-tier and month-tier separator headers, but both rendered as plain, always-expanded divs — the pre-#399 month accordion (collapsible header, collapsed by default) never made it into the new `renderSidebar()`. `groupShotsByDay()` now tags each group with `tier: 'day' | 'month'`; month-tier groups (shots older than ~14 days) render as a `sidebar-month-header` button (▸/▾ chevron + "Month Year") with a collapsible `sidebar-month-body`, starting collapsed unless already expanded this session (in-memory `S._expandedMonths` Set, not persisted to localStorage). Recent day-tier groups (Today/Yesterday/weekday+date) are untouched and stay always-expanded. Verified against a real production `/api/backup` export (143 shots across April–July 2026) via a direct Node script calling `groupShotsByDay()`. Closes #439

### Added
- **Coffee Library: bean and grinder photos open in the fullscreen lightbox on click.** Both now reuse the same `openLightbox()` component already used for shot photos in the sidebar, for a consistent click-to-enlarge interaction across the app. Closes #440, closes #441

## [2.8.0] – 2026-07-21

### Fixed
- **Shot annotations silently failed to save whenever no Orders drink menu was configured.** Found while verifying the #430 auto-save round end-to-end against a real running instance without Orders set up (the common case for any non-commercial install). The frontend always sends `drinkType: null` for "no drink assigned" — the same shape `milkType` already handled — but `annotationSchema` only had `.nullable()` on `milkType`/`rating`/`score`/`recipeId`/`beanBagId`, not `drinkType`. Every `POST /api/shots/:id/annotate` with no drink selected returned a 400 "Validation failed", so a save that looked successful in the UI (or simply didn't) was silently discarded server-side. Closes #434
- **Generic Shopify bean import: brew-guide fields, roaster/producer/image drop.** Ground-truthed against a real re-import of sproutcoffeeroasters.art/products/flower-power. The brew guide's Temp/Time/Ratio lines now map into the bean's structured `brewTempC`/`brewTimeS`/`brewRatio` fields (ranges resolved via midpoint, consistent with existing altitude-range handling), plus the pre-infusion caveat into `brewNotes`. Fixed cheerio's `.text()` silently concatenating adjacent block-level content with no separator (e.g. "EspressoIn: 19.7gOut: 48g") — accordion text extraction now inserts newlines at `<br>`/`<p>`/`<div>`/`<li>`/heading/`<tr>` boundaries. Roaster name now prefers a real name (`og:site_name`/header-logo-alt) over the bare hostname. The producer field was parsed but silently dropped before reaching the import dialog — now applied. Bean images were silently dropped whenever the real photo exceeded the old 1.5MB cap (real-world case: a 1.7MB Shopify photo) — cap raised to 4MB. Closes #433

### Added
- **Grind setting surfaced in shot detail, baseline chip, and sidebar.** The shot detail's Bohne & Mühle recipe card now shows the grind setting alongside the grinder. The newest shot of a bean shows a "Letzter Mahlgrad" baseline chip with the last recorded grind setting for that bean, so baseline and correction read together next to the grind advice. Sidebar shot cards' meta line includes the grind setting too. Closes #429

### Changed
- **Mobile: Shots tab now opens the shot detail directly.** Correction of #425's interpretation — the bottom-nav Shots tab opens the shot detail (honoring the last-selected shot via `localStorage`, falling back to the newest) instead of the shot list. The list is now reachable exclusively through the left burger drawer. Closes #431
- **Annotation panel: redundant explicit Save button removed.** Auto-save already existed; the button was redundant. `#autoSaveStatus` now carries the full lifecycle ("Speichert…" → "Gespeichert" with a check icon), with flush-on-blur, visibilitychange, mode-switch, and shot-switch so no debounced edit is silently lost — the button used to be the only thing catching a pending edit in those moments. Closes #430
- **Desktop topbar: redundant GLP brand icon removed.** The purple icon in `#content-topbar` duplicated information already implicit from the Home Assistant ingress framing; already hidden on mobile, now removed on desktop too. Closes #432

## [2.7.1] – 2026-07-21

### Fixed
- **Add-on failing to start on arm64/armv7 since v2.6.1.** better-sqlite3 only checks whether a prebuilt native binary exists for the target platform, not whether it's actually glibc-compatible: the bundled arm64 prebuild requires glibc ≥2.38, but `node:22-slim` (Debian Bookworm) only ships 2.36, and armv7 had no bundled prebuild at all — so the DB layer crashed on startup on both ARM architectures. The Dockerfile's prod-deps stage now builds better-sqlite3 from source for every non-amd64 target, running under QEMU on the real target architecture instead of the previous `--platform=$BUILDPLATFORM` cross-compile pin, so the compile happens against that image's actual glibc. amd64 is untouched and keeps its already-verified prebuilt binary. Verified with real QEMU builds, container runs, and HTTP round-trips (`POST /api/library/bean`, `GET /api/library`) for all three architectures — amd64 315MB (unchanged, ~33s cached build), arm64 330MB (~17min from-source build, clean start), armv7 267MB (clean start). Closes #428, closes #419

## [2.7.0] – 2026-07-21

### Changed
- **Desktop nav moved from left rail back to a horizontal topbar tab row.** v2.6.0's collapsible left nav rail is removed again after real ingress testing showed it stacking a second left-hand menu on top of Home Assistant's own ingress sidebar. Desktop nav is now a horizontal tab row in `#content-topbar` (pre-#411 `#mode-bar`/`.mode-btn` visual language: raised active surface, hidden-scrollbar horizontal overflow); nav button ids (`btnShots`, `btnLive`, ...) are unchanged so `mode.js`/`status.js` keep working unmodified, and the rail footer's machine online-dot/name folds into the topbar next to the machine switcher. If you liked the nav rail, please comment on the repo. Closes #424
- **Mobile: burger drawer reopens the shot list from any view.** A new burger button (`#mobileDrawerBtn`) slides `#sidebar` in as an overlay drawer with a backdrop, closable via swipe-left or backdrop-tap, alongside the existing bottom nav — purely additive, the #403/#410 Shots-primary-screen flow is untouched. Closes #425
- **Shot sidebar: hybrid date grouping.** Recent shots (today/yesterday, up to ~14 days) keep per-day buckets; older shots collapse into per-month buckets ("Juli 2026") instead of one bucket per day forever. Closes #426

### Added
- **Generic Shopify bean import enriched from theme HTML detail.** Some Shopify themes only render process/variety/producer/region/origin/elevation/tasting-notes/brew-guide/roast-type into the product page's HTML, not the `/products/<handle>.js` JSON the importer reads — verified live against sproutcoffeeroasters.art (Sprout Coffee Roasters). A bounded, SSRF-checked second fetch of the product page (only when the JSON left detail fields empty) scrapes accordion label:value lines, the tasting-notes subtitle, and the brew-guide recipe block into the bean's notes, filling gaps without ever overwriting JSON-derived values. `roastType` is now also derived from the JSON's own options/tags, and elevation parsing recognizes plain-digit/MASL shapes alongside the existing German thousands-dot format. Closes #423

### Fixed
- **`ERR_ERL_KEY_GEN_IPV6` startup warning silenced.** `express-rate-limit`'s own `ipKeyGenerator` normalization helper now wraps the raw socket address so IPv6 addresses bucket correctly, removing the non-fatal validation warning without changing rate-limit bucketing for the LAN/HA-Ingress traffic this limiter actually sees. Closes #422

## [2.6.1] – 2026-07-21

### Fixed
- **Decorative emoji fully purged from shipped UI.** Two follow-up passes complete the #417 no-emoji rule started in v2.6.0: an exhaustive sweep over every js/html/css file in `public-src` (not just the previously grep-missed subset), plus the items flagged out-of-scope in the last round (bean-age hint, barcode/URL-import/settings buttons, the experimental-machine badge). Remaining hits — sort-by-rating star, chart time-domain tab, channeling warning badge, theme toggle buttons, verdict headline/grind-advice icons, comp-shot-grind and ordered-by badges — are now shared stroke-SVG icons from a new `public-src/icons.js` module, with i18n values cleaned across all 6 locales. No decorative emoji remain anywhere in the shipped UI; what's kept is user-entered content (order-item emoji picker, milk-emoji fallback), country flags, and typographic/technical symbols (✓ ✕ ★ ⚠) that carry real meaning rather than decoration. Closes #417
- **Node.js 20 → 22, better-sqlite3 12.11.1 → 13.0.1.** better-sqlite3 13.x moved to N-API and requires Node ≥22, which was blocking Dependabot's dependency bump. CI's `setup-node` and all three Dockerfile build stages now target `node:22-slim`; the dependency is pinned to the exact 13.0.1 release matching the existing pin convention. Verified with the full test suite, a manual DB smoke test through the real `ShotRepository` API, and a full amd64 Docker build with a real HTTP round-trip. **arm64/armv7 images were not tested against real hardware in this round** — see #419; if the add-on fails to start on an ARM device after updating, roll back to v2.6.0 and please report it on that issue.

### Added
- **App-shell redesign — "Rail + Panel."** Shell-only redesign (verdict header, recipe/process zones, charts and view-switching logic untouched). Desktop: a collapsible left icon+label nav rail replaces the horizontal `#mode-bar` entirely, collapse state persisted in `localStorage` (`glp_rail_collapsed`); the multi-machine switcher and the shot-sidebar's re-expand button move into a new slim `#content-topbar`. Nav button ids are unchanged from the old mode-bar so `mode.js`'s active-state toggling and `status.js`'s live/orders visibility gating keep working unmodified. Closes #411
- **Rich sidebar shot cards restored, grouped by day.** The shot sidebar goes back to rich 3-line cards (thumbnail, profile name + score pill + machine badge, coffee + dose, star rating + grinder + time-of-day), partially reverting v2.4.0's flattened 2-line row. Per-row timestamps are replaced by day-separator group headers ("Heute"/"Gestern"/date), backed by a new pure `groupShotsByDay()` helper (`public-src/utils.js`) with its own unit tests. Closes #412
- **Mobile: shot list becomes the primary "Shots" screen.** Bottom nav and the "Mehr" sheet get inline stroke-SVG icons instead of emoji (active state uses the accent token). The shot list is no longer a drawer/overlay — tapping "Shots" pushes to a real list screen, and tapping a shot pushes to its detail view with a back-chevron returning to the list (`setMobileShotSubview()` in `sidebar.js`). Closes #410

### Fixed
- **Sidebar text unreadable in light themes.** Hardcoded `color: #fff` on `#sidebar h2` and `.profile-name-sidebar` made shot-list text unreadable in light/Crema themes; swapped to the existing `--gray-200` "brightest text" token used elsewhere. Verified in stock light and light+Crema. Closes #405
- **Verdict header unreadable in light themes.** `.sprofiler-header h1`, `.verdict-headline` and `.verdict-ring-inner`'s score number all hardcoded `color:#fff`, making the shot title and verdict headline invisible against the light/Crema themes' near-white content background. Swapped to the same `--gray-200` token used for the #405 sidebar fix. Verified via `getComputedStyle` in dark, light+amber and light+crema, not just a visual check. Closes #413
- **Decorative emoji replaced with stroke-SVG across the shell chrome.** The remaining decorative ☕ outside the nav chrome (empty-state icon, live-idle icon, favicon) is now the same inline stroke-SVG cup mark used for the rail brand logo; the trailing "☕" dropped from the `preheat_ready` string in all 6 i18n files (#414). The preheat widget's 🔥 warming icon and the orders menu's trending-toggle 🔥 are now the same inline stroke-SVG flame (#415). The orders menu's bean/milk toggle buttons and their inline notes (🫘/🥛) are now stroke-SVG bean and milk-carton icons (#416). User-generated content (the order-item's own emoji picker, the user's milk-emoji fallback) is deliberately left untouched — out of scope. Closes #414, Closes #415, Closes #416

Known follow-up left open deliberately: an app-wide emoji purge in view content (beyond the shell chrome touched here) is tracked as #417, not included in this release.

## [2.5.0] – 2026-07-20

### Added
- **Ghost curve + delta chips for same-profile auto-compare.** A new `ShotRepository.findPreviousByProfile()` looks up the most recent prior shot with the same profile on the same machine; `GET /api/shots/:id` gains an additive `previousShotId`/`previousShot` field. The verdict header now shows a score delta chip (e.g. "+2 vs. Shot 1"), the Process zone's pressure/flow/temp metrics get signed delta chips against that previous shot, and the chart overlays the previous shot's pressure/flow/weight curves as a dashed, lower-opacity ghost — all omitted when there's no previous same-profile shot. The pre-existing explicit A/B compare feature is untouched; this is a same-profile-only auto-compare, not a general diff tool. Closes #402
- **Mobile bottom navigation + above-the-fold shot detail.** On narrow viewports the horizontal mode-bar tab row is replaced by a bottom nav (Shots/Live/Bibliothek/Statistiken + a "Mehr" sheet collapsing Bezugslog/Wartung/Einstellungen/Bestellungen), reusing the #397 pill visual language. Tapping "Shots" opens the shot list as its own reachable view instead of a permanently-docked column; the mode bar survives only to host the multi-machine switcher and auto-collapses when there's nothing to show. The #399 hover-only compare button and the star rating now get a real 44x44px touch target under `@media (hover: none)`, gated on touch capability rather than viewport width. Verified via Playwright at 390x844: bottom nav replaces the tab row, and the verdict header + recipe zone + full chart render above the fold. Badge counts (Wartung/Bestellungen pending) are not yet mirrored into the "Mehr" sheet — only visibility gating is; likewise the live status pulse isn't mirrored onto the bottom-nav Live icon, only show/hide. Closes #403
- **Crema accent theme with serif bean names + refined library cards.** A sixth `[data-accent]` theme — warm espresso-brown neutrals (not just accent tokens) with a warm accent color, dark and light variants, both contrast-checked ≥4.5:1 against the same floor established for the existing scale in #397. A bundled Fraunces (SIL OFL) `@font-face` (`public-src/fonts/`) serves both the browser and the server-side share-card canvas renderer (`lib/card.js`) with no external font CDN, so it works offline/behind HA ingress; applied only to bean names in the Bibliothek view and the share card via `.serif-display` — never on numeric/data displays. Bean library cards gain an origin eyebrow line above the name, flavor tags move from filled badges to outline-style pills, and a proportional stock-remaining bar sits next to the existing gram figure. Closes #404

## [2.4.0] – 2026-07-20

### Added
- **Verdict-first shot detail.** A new verdict header sits at the top of the shot detail — a score ring (conic-gradient, unified scale) plus the dial-in advice rewritten as a plain-language headline with a subline (profile, shot no., bean, duration, avg pressure) — replacing the old green dial-in banner and the separate top-right score badge. Metrics below are regrouped into two zones: **Recipe** (dose→yield, ratio + EY, duration + phases, bean & grinder) as large cards above the chart, and **Process** (pressure avg/max, pump flow avg, temp avg ±σ) as compact cards below it; the chart itself is unchanged. Weight-flow avg/max is dropped from the always-visible view and the mobile-only duplicate phase subtitle is retired since phases now render once, inside the duration card, at any viewport width. No shot-to-shot delta view yet — this round is the header/grouping redesign only, deltas are a follow-up. New i18n strings added to all 6 languages. Closes #398
- **Sidebar shot list rebuilt as fixed data rows.** Each row is now a consistent 2-line layout: profile name + right-aligned score (unified scale) on line 1, "dose g → yield g · duration · date" in tabular-nums on line 2 (falls back to the bean name when dose/yield aren't both known yet). Rows are ≥48px tall with a rounded hover/active surface and an inset accent bar instead of a bottom-border separator; the compare button now only appears on row hover/focus on pointer devices (always visible on touch, where there's no hover to reveal it), while staying keyboard-reachable via `:focus-within`. Closes #399
- **Design tokens foundation.** Border radii consolidated to a single `--radius` token; the shot-score color scale is now one shared 3-tier rule (green ≥90, yellow ≥70, red below) via `scoreClass()`/`scoreColor()` in `utils.js`, replacing five separately-implemented threshold checks across the sidebar, shot detail, analytics and the dial-in wizards; `tabular-nums` applied globally so numeric metrics (scores, durations, dates) stop jittering as digits change; the mode tab bar restyled as segmented pills; muted gray label colors raised to a clear ≥4.5:1 contrast ratio. The sidebar hint box is removed — its content is now surfaced as a tooltip on the compare button, translated in all 6 languages. Closes #397
- **Richer generic Shopify bean import results.** The curated flavor-term vocabulary gained specialty/English terms (lychee, tropical, lactic, guava, passion fruit, papaya). A new heading-agnostic `matchFlavorTerms()` extracts the curated-vocabulary scan out of `extractFlavorKeywords()` so the generic Shopify/JSON-LD/OpenGraph parsers can use it directly — `extractFlavorKeywords()`'s "Sensorik/Geschmack/Aromen" heading requirement is elbgold-specific and previously returned empty for any shop without that heading, regardless of vocabulary matches. The generic Shopify parser also stops trusting a vendor value that doesn't read as a real roaster name (e.g. a shop-tag-style value like "Taste Profile_…"), falling back to the shop's own domain for the roaster field instead. Closes #400

## [2.3.0] – 2026-07-16

### Added
- **Screenshots pipeline seeds a second (GaggiMate) machine.** `scripts/screenshots.mjs` now registers a second machine and attributes two of the four demo shots to it, so regenerated screenshots show the multi-machine switcher and per-machine UI instead of a single-machine install. The GaggiMate shots' datapoints are decoded through the real production `.slog` parser (`lib/machines/gaggimate/history.js`) from a synthetic buffer, not hand-built — same field-layout convention verified against a real device for #388. Added a new `analytics-machines.png` screenshot (machine comparison, bean ranking, weekday×hour heatmap, dial-in progression) alongside the existing set; `maintenance.png`/`analytics.png` regenerated to reflect the #393/#394 redesigns. DOCS.md, DOCS.de.md and the README features table updated for the new maintenance dashboard and new statistics. Closes #395
- **Four new Analytics charts.** Weekday × hour heatmap (a true 7×24 shot-count matrix, same visual language as the existing calendar heatmap); a sortable Bean Ranking table (shots, avg score, last grind setting used, and a last-5-vs-previous-5 scored trend indicator); a Machine Comparison table (avg score, avg duration, temperature stability — mean |T−target| — per machine, shown only once ≥2 machines are registered, deliberately ignoring the active-machine scope since comparing machines only makes sense across all of them); and a per-bean Dial-In Progression chart (grind setting + score across that bean's own shot sequence, with a bean picker), reusing the same bean-name linkage convention (case-insensitive `annotation.coffee` match) used elsewhere. Closes #394
- **Maintenance view redesign: dashboard layout.** Replaced the maintenance view with the "Dashboard" variant (of three mockups): summary tiles (due/soon/ok counts + log entries this year), an "Als Nächstes" banner naming the single most overdue task and machine with an inline done-button, a machine filter segment control (independent of the app's global machine switcher, hidden on single-machine installs), compact task tiles (status pill, progress bar, machine tag — "geteilt" for shared equipment like the water filter and grinders, shown once) with the threshold input/shots-or-days toggle/guided-flow now behind a per-tile "Details" expand instead of always visible, and the maintenance log as a filterable table (Date/Maintenance/Machine/Shots/Notes) with machine badges. Builds on #392's read-only per-machine grouping — done/threshold actions now write to the specific machine each tile actually belongs to (never silently to the wrong one or to whichever machine happens to be globally active), verified end-to-end against a real server + browser with two registered machines. `GET /api/maintenance/log` gained an optional `machineId` query param (including `all`), fully backward compatible with the previous no-param (= every machine) behavior. No emoji anywhere in the new UI — task icons are inline SVG, and the done/guide/delete buttons use plain translated text. Closes #393

### Fixed
- **Home Assistant tabs reloaded on their own whenever GLP was open through Ingress.** `public-src/main.js`'s one-time service-worker cleanup called `getRegistrations()` and unregistered every registration for the page's origin unconditionally — but through HA Ingress that origin IS Home Assistant's own origin, so this was also unregistering HA frontend's own service worker. HA re-registers it and `clients.claim()` fires a `controllerchange` event that HA's frontend reacts to by reloading every open tab. The cleanup now only unregisters a registration whose active/waiting/installing script exactly matches GLP's own `sw.js` URL, never touching anything else sharing the origin. Closes #387
- **Maintenance counters were wrong in "all machines" mode.** The frontend sends `machineId=all`, but the backend's `activeMachineId()` did `parseInt('all')` -> `NaN` and silently fell back to machine 1 — every "all machines" maintenance view was actually showing machine 1's counters with nothing indicating that. `GET /api/maintenance?machineId=all` now returns a distinctly-shaped payload: per-machine-scoped tasks (descaling/backflush/grouphead/gaskets) grouped under `machines[]` (one entry per registered machine), and shared-equipment tasks (waterfilter/grinder\_\*, identical across machines) computed once under `global`. The maintenance view renders a section per machine plus one shared-equipment section, each labeled with the machine's name; these "all machines" cards are read-only for now (the done/threshold controls still target a single active machine — full per-machine editing is a follow-up). Closes #392
- **Order/live-shot dates ignored the selected app language.** `views/orders.js`'s customer stats and `views/live.js`'s reference-shot selector both called `toLocaleDateString()` with no locale, so dates always rendered in the browser's own locale instead of GLP's selected language. Both now use the app's existing `toLocaleDateString(LOCALE_MAP[S.currentLang] || 'de-DE', { day:'2-digit', month:'2-digit', year:'numeric' })` idiom (see `views/analytics.js`). Also added the missing `nl: 'nl-NL'` entry to `LOCALE_MAP` — the app supports 6 languages but the map only had 5, so Dutch always silently fell back to `de-DE` formatting. Closes #391
- **Active machine selection wasn't restored on a direct (non-Ingress) browser reload.** `main.js` called `loadMachines()` (which fetches the token-gated `/api/machines`) straight from the `DOMContentLoaded` handler, before `initToken()` had ever run — so its `X-GLP-Token` header was always empty and the request 401ed for any non-Ingress session (Ingress bypasses the token check entirely, which is why this went unnoticed there). `S.machines` never populated, so the machine switcher stayed hidden regardless of the correctly-restored `localStorage` value. `loadMachines()` now runs inside the same `initToken().then()` chain as `loadData()`/`loadLibrary()`, after the token is actually available. Verified end-to-end against a real server + real browser (both `'all'` and a specific machine id now persist correctly across reload). Closes #390
- **"↩ Letzten" grind prefill ignored the bean's actually-last-used grind.** `quickClone()`'s call into `suggestGrindDoseForBean()` prioritized the best-scoring historical grind combo (then a stale `knownGrindSettings[0]`) and only fell back to the bean's most recent annotated shot last — but users expect "Letzten" to mean the grind they last used for this bean. `suggestGrindDoseForBean()` gained an opt-in `{ preferMostRecent: true }` flag (used only by `quickClone()`) that checks the bean's most recent annotated shot first; every other caller (the bean-select change handler, dial-in wizard, Coffee Library) keeps its original best-combo-first priority unchanged. Also: `quickClone()` now prefers the currently-viewed shot's own bean when one is already annotated, instead of always deriving the bean from the chronologically previous shot. Closes #389
- **P-Q curve was empty for GaggiMate pressure-profiled shots.** `lib/machines/gaggimate/history.js`'s `toGlpShot()` mapped `pumpFlow <- tf` (target flow) instead of `fl` (actual pump flow); on a pressure-profiled shot the device never sets a flow target, so `tf` is all zeros and the chart's `f[i] > 0` filter dropped every sample. Verified against a real payload from a GaggiMate dev simulator. Fixed to `pumpFlow <- fl`; `weightFlow` (GaggiMate has no scale-derived flow field) is left unset rather than deriving a noisy, redundant copy of `fl` from weight deltas. `lib/card.js`'s share-card stat computation is now null-safe for the resulting all-zero `weightFlow` array (previously would have thrown on `Math.max(...[])`/`avg([])`). Closes #388

## [2.2.6] – 2026-07-15

### Fixed
- **Mobile: machine switcher collapsed to an icon-only control.** On narrow viewports the topbar machine select rendered the full machine name, eating roughly a third of the mode bar and forcing the view tabs into scroll. Since the active machine's name is already shown in the subtitle line, the select now collapses to a centered chevron (~34px tap target) below 768px — native picker behavior unchanged, CSS-only. Closes #385

## [2.2.5] – 2026-07-15

Security-hardening round driven by the CodeQL code-scanning rollout: all 21 alerts from the first full scan are now resolved — 12 fixed in code, 4 scoped out (dev-wrapper directory excluded from analysis), 4 dismissed as false positives / accepted risk after per-alert call-path assessment (#377), 1 (lightbox XSS) already fixed in v2.2.4.

### Fixed
- **Type confusion in image upload validation (CodeQL critical).** `ImageService.saveUploadedImage()`'s buffer/content-type checks were buried in a compound guard chain that couldn't be statically proven to dominate later use; hoisted into standalone early-return type guards at the single choke point serving all three upload call sites (shot photo, bean image, grinder image). A follow-up hardened the remaining request-derived parameter CodeQL traced past the first fix. Closes #373
- **Polynomial ReDoS in custom Shopify-domain parsing (CodeQL high).** `routes/import.js` used a backtracking `.replace(/\/.*$/, '')` on user-provided domain strings; replaced with a linear `indexOf`/`slice` equivalent, verified byte-identical on legitimate inputs, with a pathological-input regression test. Part of #373
- **Prototype-pollution hardening (CodeQL medium ×4).** `routes/maintenance.js`'s `isValidTask()` now explicitly rejects `__proto__`/`constructor`/`prototype` ahead of its whitelist (the whitelist already made the flagged assignments unexploitable in practice — hardened so the guarantee is explicit and statically verifiable), and `profile-dialin-convergence.js`'s path-walking assignment refuses the same dangerous keys. Closes #371
- **SSRF defense-in-depth on machine adapters (CodeQL critical).** Both machine adapters' `baseUrlFor()` now re-validate the target host via `assertMachineHost()` at request time — closing a real gap where the default machine's host (seeded from add-on options at migration, bypassing the save-time check) and pre-v2.1.1 rows could carry never-validated values. The three remaining SSRF alerts were assessed as already-guarded or false positives (hardcoded supervisor URL; import/image allowlists) and dismissed with documented reasoning. Closes #377

### Added
- **Global API rate limiting.** New `express-rate-limit`-based app-level limiter (600 req/min per client, env-overridable, static assets exempt) as an outer backstop to the existing per-route limiter helper; 429 responses use the app's standard JSON error shape. Keyed off the raw socket address, consistent with the app's existing distrust of client-supplied forwarding headers. Closes #374
- **CodeQL scan scoping.** New `.github/codeql/codeql-config.yml` excludes the `gaggiuino-local-profiler-dev/` bootstrap wrapper (not shipped app code) from analysis. Part of #374

## [2.2.4] – 2026-07-14

### Fixed
- **Shot titles showed the raw synthetic multi-machine id** (e.g. "Shot 20000003") instead of a human-friendly number. Shots on non-default machines get a synthetic global id (`machineId * 10,000,000 + nativeId`) so ids never collide across machines — correct internally, but confusing to show when the machine name is already in the subtitle. `ShotRepository._hydrate()` now exposes a `nativeId` field (via the existing `toNativeShotId()` helper), used for display in the shot title, compare title, and sidebar list; the raw `id` is unchanged everywhere else (API calls, exports, dataset attributes). Closes #359
- **`lightbox.js` built its overlay via unescaped `innerHTML` string interpolation** — CodeQL (newly enabled this round) flagged this as a high-severity DOM XSS risk: a URL containing quote/angle-bracket characters could break out of the `src` attribute and inject arbitrary HTML/script. Current callers only ever pass a browser-normalized blob URL, but the function was unsafe by construction. Rebuilt via `createElement`/property assignment instead, which can never be parsed as HTML regardless of content. Closes #369

### Added
- **Sidebar shot thumbnail now opens full-size on click**, using the same reusable lightbox already used by the annotation panel's own photo, instead of just selecting that shot row. Closes #367

## [2.2.3] – 2026-07-14

### Fixed
- **GaggiMate shot duration displayed 100× too high (e.g. a ~28s shot showed as "2817s").** `lib/machines/gaggimate/history.js`'s `toGlpShot()` stored the `.slog` header's raw `durationMs` directly, but GLP's own convention is `shot.duration / 10 = seconds` (deciseconds). Now converts with `Math.round(durationMs / 100)`. Live-verified against a real GaggiMate test shot. Closes #344
- **GaggiMate shot profile name always showed "Unbekanntes Profil"/"Unknown Profile" even though the device correctly reported "Default".** Two compounding bugs: `history.js`'s `toGlpShot()` returned a snake_case `profile_name` field while the frontend only ever reads camelCase `shot.profileName`/`shot.profile?.name`; and separately `lib/repositories/ShotRepository.js`'s `_hydrate()` only ever returned the DB's `profile_name` column, never a `profileName` field, regardless of which name an adapter used when saving. Both fixed — `profileName` now flows correctly end to end. Closes #345
- **Shot detail subtitle always showed the default machine's hostname, regardless of which machine's shot was open.** `public-src/components/status.js`'s periodic status poll sets a single global `machineSubtitle` from `GET /api/status`'s `machineHostname` — correct for the default machine, but never updated for a differently-scoped shot. `public-src/views/shots/index.js`'s `updateView()` now looks up the viewed shot's own machine (via `S.machines`, same pattern as the sidebar's machine badge) and sets the subtitle accordingly, guarded against being clobbered by the next periodic poll tick (same "last call wins" pattern as #333). Closes #346
- **Machine switcher dropdown still visually stood out after v2.2.0's #337 fix.** The previous fix correctly stripped native `<select>` chrome, but kept a filled `--gray-800` background + border box at rest — the only boxed control in an otherwise fully flat topbar (`.mode-btn` tabs, `#btnSettings` gear are all transparent/borderless except on hover). Resting state is now transparent/borderless like its neighbors; background/border only appear on hover/focus. Closes #347
- **Sidebar shot thumbnail shifted text alignment between shots with and without a photo.** `.shot-thumb` was a flex sibling placed before `.shot-text`, so text started ~44px further right for shots with a photo than for shots without one. Thumbnail is now absolute-positioned (top-right) outside the flex flow, with `.shot-text` always reserving the same padding-right regardless of photo presence. Closes #348

### Changed
- Enabled Dependabot security updates (npm + github-actions, weekly) and added a CodeQL code scanning workflow (javascript-typescript) — both free for public repos, previously absent. Existing `test.yaml`/`build.yaml` CI is unchanged. Closes #349

## [2.2.2] – 2026-07-14

### Fixed
- **GaggiMate shot sync still failed after v2.2.1's WS fix — now with `Request failed with status code 404` instead of a timeout.** `lib/machines/gaggimate/adapter.js`'s `getShot()` built the per-shot history URL from the plain numeric shot id (e.g. `/api/history/2.slog`), but the real GaggiMate firmware requires the id zero-padded to 6 digits (`/api/history/000002.slog`) — the unpadded form 404s. `getLatestShotId()`'s `index.bin` URL was already correct and untouched. Live-verified against a real GaggiMate device: unpadded ids 404, zero-padded ids return the genuine `.slog` binary (`Content-Type: application/octet-stream`, `SHOT` magic). New regression test uses a mock HTTP server that only answers on the padded path, so a silent regression back to unpadded ids would fail CI, not just live hardware. `lib/machines/gaggimate/adapter.js`, `test/gaggimate-ws-client.test.js`. Closes #343

## [2.2.1] – 2026-07-14

### Fixed
- **GaggiMate profile fetches and profile CRUD always timed out against real hardware, even though the machine responded correctly and fast.** `lib/machines/gaggimate/ws-client.js`'s `request()` correlates responses to requests via a client-generated `rid`, sent as a JS number — but the real GaggiMate firmware echoes it back in the response frame as a string. The strict `!==` comparison between a number and a string never matches in JS, so every correct, near-instant response (`res:profiles:list` and friends) was silently discarded and the call hung for the full 8s timeout before failing with "Timed out waiting for ... from the machine". Live-verified against a real GaggiMate device: the raw response arrived and matched correctly within ~44ms once the comparison was made type-tolerant (`String(msg.rid) !== String(rid)`). This is also the likely cause of the v2.2.0-introduced multi-machine shot sync (#341) intermittently timing out for GaggiMate machines — repeated 8-second-long stuck WS connections to the same ESP32-class device plausibly starved concurrent HTTP shot-sync requests of a free connection slot. `lib/machines/gaggimate/ws-client.js`, `test/gaggimate-ws-client.test.js` (new regression test). Closes #342

## [2.2.0] – 2026-07-14

### Fixed
- **Multi-machine shot sync now actually runs for every registered machine, not just the default one.** Adding a second machine (e.g. GaggiMate) via Settings → Machines and passing its connection test never actually synced its shots — the sync/poll pipeline was 100% legacy and only ever talked to the default machine's `opts.machine_host`, even though the adapter/registry system already implemented `getLatestShotId()`/`getShot()` for every machine type. `lib/sync.js` now additionally loops over every other enabled registered machine via `getAdapter(machine)` and ingests their shots under the existing synthetic shot-id scheme, on top of the default machine's own `syncShots()` path (left untouched). Wired into `server.js`'s scheduler and `routes/system.js`'s manual `/api/sync`. Also fixes a scoping bug this change would otherwise have introduced: `shotService.getAll()` with no argument returns every machine's shots mixed together (by design, for the all-machines shots list view), so the default machine's own max-id lookup in `syncShots()`/`syncAfterBrew()` now stays explicitly scoped to machine 1 — otherwise it could pick up another machine's much larger synthetic id and think it's already caught up, silently stopping its own sync. Live status/brew-detection for non-default machines remains deferred (unchanged, already gated behind a visible "not available" banner rather than silently broken) — a documented follow-up, not a regression. `lib/sync.js`, `lib/services/ShotService.js`, `server.js`, `routes/system.js`. Closes #341
- **Bibliothek → Profile tab now shows the active machine's own Gaggiuino profiles**, not always the default machine's. `routes/system.js`'s profile routes (`GET /api/machine/profiles`, `POST /api/machine/profile/set`, CRUD `/api/machine/profile[/:id]`) exclusively used the legacy single-machine config and never consulted the multi-machine registry; they now accept an optional `machineId` (query param on GET, body field on POST/PUT/DELETE), resolve the target machine via the registry (default machine #1 if omitted, for backward compatibility), and call that machine's own adapter instead of the global legacy config. Write operations are gated by `adapter.capabilities().profileEdit` and degrade to a structured 501 for machines that don't support it (currently GaggiMate, intentionally) instead of crashing or silently touching the wrong machine. Switching the topbar machine dropdown now re-triggers the Profile tab's fetch immediately instead of only on page load. `routes/system.js`, `public-src/views/library-profile-editor.js`, `public-src/components/machines-settings.js`. Closes #340
- **Wartung (maintenance) — descaling/backflush/grouphead/gaskets are now scoped per machine.** The maintenance view had zero per-machine concept: switching the topbar machine dropdown to a second machine still showed the first machine's descaling/backflush/grouphead/gasket state and "shots since" counts, even for a machine that had never brewed a shot. The DB schema and `ShotRepository` already supported per-machine scoping (#317/#325); this threads `machineId` through the maintenance repository/service/routes/frontend for these four boiler/group-head-specific tasks, while keeping waterfilter and grinder tasks global since that equipment is genuinely shared across machines (new `isGlobalMaintenanceTask()` in `lib/constants.js`). `lib/constants.js`, `lib/repositories/LibraryRepository.js`, maintenance routes/service/frontend. Closes #338
- **Coffee library (beans/grinders) shown globally again, regardless of active machine.** Beans and grinders are shared consumables/equipment, not scoped to a single machine — the #334 display filter hid any bean/grinder with shot history on another machine, which emptied the library almost entirely as soon as a second (freshly added, 0-shot) machine was selected in the topbar. Removes the `_usedOnActiveMachine()` filter from `renderBeanList()`/`renderGrinderList()`, and drops the now-unused `lib_empty_beans_machine`/`lib_empty_grinders_machine` i18n keys from all 6 language files. Closes #339
- **Machine switcher dropdown restyled to match the dark theme.** Strips native `<select>` chrome (`appearance: none`), adds a custom SVG chevron arrow, and adds hover/focus states consistent with other bordered controls in the stylesheet, so the dropdown no longer renders as a plain unstyled OS-native select on top of the dark UI. `public-src/style.css`. Closes #337

## [2.1.1] – 2026-07-13

### Fixed
- **CRITICAL: could not add any machine with a real LAN host — the entire point of multi-machine mode has been broken since v2.0.0's release.** `POST /api/machines`/`PUT /api/machines/:id` validated the host with `assertPublicHost()` (`lib/ssrf-guard.js`), which blocks private/RFC1918 addresses — the correct threat model for the bean-import route it was originally built for (arbitrary, user-supplied external URLs), but exactly backwards for a machine host, which is the app owner's own trusted local-network configuration and is *expected* to be a private address (`10.x`, `192.168.x`, `gaggia.intern`, ...). Every attempt to add a second machine via Settings → Machines silently failed — `saveMachineForm()` (`public-src/components/machines-settings.js`) did nothing at all when the save request wasn't `ok`, so there was no visible error either. Only the default machine (seeded directly via `registry.createMachine()` at migration time, bypassing this route entirely) ever worked. Added a narrower `assertMachineHost()`/`isLoopbackOrMetadataAddress()` (blocks only loopback, link-local and the cloud-metadata address — not RFC1918 ranges) for machine hosts specifically; `assertPublicHost()`/`isPrivateAddress()` are unchanged for the import route's actual SSRF threat model. `saveMachineForm()` now also surfaces the actual server error to the user instead of failing silently. `lib/ssrf-guard.js`, `routes/machines.js`, `public-src/components/machines-settings.js`, `public-src/i18n/*.js` (all 6, new `settings_machine_save_error`), `test/ssrf-guard.test.js` (new), `test/machines-api.test.js` (existing test previously encoded the bug as "correct" behavior — corrected). Closes #336

## [2.1.0] – 2026-07-13

### Added
- **Per-machine shot count in Settings → Machines**, computed client-side from the already-loaded shot list (each shot carries `machineId`) — no backend change. `public-src/components/machines-settings.js`, `public-src/i18n/*.js` (all 6, new `settings_machine_shot_count`).
- **Coffee library now respects the topbar machine switcher.** With a specific machine selected (not "All machines"), the bean/grinder lists only show items actually used on that machine — a bean/grinder with shot history on *other* machines but none on the active one is hidden, but one with *no* shot history anywhere (e.g. freshly added) always stays visible. Pure client-side filter reusing the existing machine-scoped `S.shots` from #325 — no new data model, no per-bean/grinder machine assignment. `public-src/views/library.js`, `public-src/components/machines-settings.js`, `public-src/components/mode.js`, `public-src/i18n/*.js` (all 6, new `lib_empty_beans_machine`/`lib_empty_grinders_machine`). Closes #334

## [2.0.1] – 2026-07-13

### Fixed
- **Sidebar shot counter (flap digits) stuck at "0000" after upgrading to v2.0.0**, even though the header text next to it (`Shots (N)`) correctly showed the real count. Regression from #325: `loadData()` and `loadMachines()` both fire around startup with no fixed order, and `loadMachines()`'s first-run default-machine bootstrap calls `applyActiveMachineChange()`, which re-filters `S.shots` from a possibly-still-empty `S.allShots` and calls `renderSidebar()`. If that 0-count call happened first, `updateFlapCounter()`'s one-time deferred startup animation (350ms) got scheduled against it — and then fired *after* the real count had already been shown correctly, clobbering it back to zero. `updateFlapCounter()` now cancels a still-pending deferred flip when a later call arrives, so whichever call is genuinely last always wins, matching how the header text already behaved. `public-src/components/sidebar.js`. Closes #333

## [2.0.0] – 2026-07-13

### Added
- **Multi-machine core: GLP can now manage more than one espresso machine from a single add-on instance.** New SQLite `machines` table (name, type, host, switch entity, enabled) with an in-app registry API (`GET/POST /api/machines`, `PUT/DELETE /api/machines/:id`, `POST /api/machines/:id/test` reachability probe — host validated through the existing SSRF guard). On first start after upgrade, the legacy `machine_host`/`switch_entity` add-on options are automatically migrated into machine #1 ("Gaggiuino", marked as the default machine) — **no manual steps required**, and every existing endpoint that doesn't pass a `machine` parameter keeps behaving exactly as before, addressing the default machine. New adapter layer (`lib/machines/`) defines a common interface (`getStatus`, `getLatestShotId`, `getShot`, profile CRUD, `capabilities()`) that the existing Gaggiuino REST/WebSocket/protobuf code now implements as `lib/machines/gaggiuino/adapter.js`. Shots from additional machines get a synthetic id (`machineId × 10,000,000 + native id`) so two machines' shot histories can never collide — the default machine's shot ids are completely untouched. `GET /api/status` gained an additive `machines[]` array; all existing flat fields (`machineUrl`, `machineReachable`, ...) are unchanged. `lib/db.js`, `lib/machines/`, `routes/machines.js`, `lib/repositories/ShotRepository.js`, `lib/validation/schemas.js`, `openapi.yaml`, `test/machine-registry.test.js` (new), `test/machines-api.test.js` (new). Closes #317
- **GaggiMate adapter (experimental) — GLP can now also talk to [GaggiMate](https://github.com/jniebuhr/gaggimate) machines**, a different ESP32 controller with a JSON WebSocket API (`ws://<host>/ws`, `req:*`/`res:*`/`evt:status` framing) and binary shot-history files, instead of Gaggiuino's protobuf/REST protocol. Own client implementation written from GaggiMate's public protocol description — no code or assets vendored from the GaggiMate repository (GaggiMate is CC BY-NC-SA licensed, same project-boundary rule as Gaggiuino: interoperate as a client, never embed). `lib/machines/gaggimate/ws-client.js` implements the JSON request/response correlation plus a reconnecting live-status client; `lib/machines/gaggimate/history.js` is a from-scratch parser for `index.bin` (32-byte header + 128-byte entry records) and `.slog` shot files, covering **both header versions** — v4 (128-byte header) and v5 (512-byte header with up to 12 phase-transition records) — decoding every `fieldsMask` sample field (temperature/pressure/flow/weight/resistance, correctly scaled ×10/×100 per field) into GLP's canonical ×10-scaled datapoints shape; fields with no GLP equivalent (puck flow, volumetric flow, puck resistance) are kept in a documented `gaggimateExtra` side channel rather than silently dropped. Profile CRUD (`req:profiles:list/load/save/delete/select`) is implemented but exposed **read-only** in the UI in v2.0.0 (`capabilities().profileEdit === false`) — full profile editing for GaggiMate's own JSON profile shape is a later-release stretch goal. GaggiMate has no brew start/stop API at all (on any client, not just GLP), so `capabilities().brewStart` is always `false` for this machine type. **No GaggiMate hardware was available to verify against** — built strictly from the machine's own published WebSocket API spec and shot-history format; treat as experimental until confirmed against real hardware or GaggiMate's own official desktop simulator. `lib/machines/gaggimate/` (new), `test/gaggimate-ws-client.test.js` (new, mock JSON-WS server), `test/gaggimate-history.test.js` (new, hand-built v4/v5 `.slog` and `index.bin` fixtures). Closes #318
- **Settings → Machines: manage the multi-machine registry from the app UI.** New "Maschinen" card in Settings lists all configured machines (name, type badge, default badge), with add/edit/delete and a "Test connection" button per machine, backed by the `/api/machines` API from #317. `S.machines`/`S.activeMachineId` added to app state (persisted in `localStorage`) as groundwork for a future machine-scoped Live/Shots/Analytics view — not wired into those views yet in this release, Settings-based management only. `public-src/components/machines-settings.js` (new), `public-src/index.html`, `public-src/main.js`, `public-src/state.js`, `public-src/style.css`, `public-src/i18n/*.js` (all 6). Closes #319
- **Topbar machine switcher + per-view filtering (#325)** — completes the multi-machine frontend groundwork from #319. A new `<select>` in the topbar (`#machineSwitcher`), only shown once **more than one machine is registered**, lets you pick "All machines" or a specific one; the choice persists in `localStorage` (`glp_active_machine`, same pattern as other persisted `S` fields). Shots list, Analytics and the shot count/flap counter now scope to the selected machine: `S.allShots` holds the true unfiltered fetch, `S.shots` (what every existing view already reads) becomes the machine-filtered projection via the new `filterShotsByMachine()` (`state.js`), so no per-view rewrite was needed beyond re-deriving `S.shots` on switch. In "All machines" mode with more than one machine registered, each shot row gets a small machine-name badge; a machine-scoped list omits it (redundant there). Backend: `ShotRepository`'s hydrated shot objects now include `machineId` (previously internal-only via `getMachineId()`) so the frontend has something to filter/badge on. **Live view**: gated to the default machine only — additional machines have no real live-status polling loop yet (that's `lib/poll.js`/`lib/sync.js`'s multi-machine loop, a separate follow-up not built in this round); switching to a non-default, non-"all" machine while on the Live tab shows an explanatory banner instead of a fake/frozen live chart. `lib/repositories/ShotRepository.js`, `public-src/state.js`, `public-src/components/machines-settings.js`, `public-src/views/shots/index.js`, `public-src/components/sidebar.js`, `public-src/views/live.js`, `public-src/index.html`, `public-src/style.css`, `public-src/i18n/*.js` (all 6), `test/machine-registry.test.js`. Closes #325
- **`orders.machine_id` and `POST /api/orders`'s `machine` field are now actually wired through, not just tagged for display (#326)** — completes the order-side follow-up from #29's display-only `machine` field. `POST /api/orders` now resolves `machine` (a name/slug) into a real machine registry id via a new `resolveMachineId()`, stored as `order.machineId` (falls back to the default machine when unset or unmatched — never null). `OrderRepository.save()`/`saveAll()` now also persist `machine_id` on the SQL `orders` row (the column existed since #317's migration but was never written to) — kept on the existing #327 upsert-only path, not the destructive `DELETE FROM orders` pattern #327 removed. **Fulfillment routing**: `POST /api/orders/:id/complete` now links the latest shot on the *order's own target machine* (`ShotRepository.getLatestId(machineId)`, new optional param) instead of the global latest shot across all machines — unchanged behavior for any order with no `machineId` (pre-#326) or on a single-machine install. **Stats**: `GET /api/orders/stats` gained a `byMachine` breakdown (`[{machineId, machineName, count}]`, omitted entirely on a single-machine install — nothing useful to show) and an optional `?machine=<id>` filter; `GET /api/orders` and `GET /api/orders/queue-eta` also accept `?machine=<id>` now, so a queue backed up on one machine no longer distorts another machine's ETA estimate. `routes/orders.js`, `lib/repositories/ShotRepository.js`, `lib/repositories/OrderRepository.js`, `openapi.yaml`, `test/db-routes.test.js` (+9 tests). Closes #326

- **Automatic pre-migration backup for the multi-machine upgrade.** The first start after upgrading to v2.0.0 runs `migrateMachineColumns()` unattended against every existing install's real `/data/glp.db` — before it touches anything, a full snapshot of the DB file is now written to `/data/pre-v2-migration-<timestamp>.db` (idempotent: only fires once, when the migration is genuinely about to run for the first time, never again on later starts, never on a brand-new install with no DB file yet). The migration itself was already additive (`ALTER TABLE ... ADD COLUMN machine_id ... DEFAULT 1`, no `shots`/`orders` primary-key rebuild — only the tiny `maintenance` table gets a real table rebuild, in a transaction) — this backup is an extra safety net on top, not a fix for a known-unsafe migration. `lib/db.js`, `test/machine-registry.test.js` (+3 tests).
- **GaggiMate is now clearly marked experimental in the UI itself**, not just in `DOCS.md`/the README feature table: the machine-type dropdown in Settings → Machines shows "GaggiMate (experimental)", and any configured GaggiMate machine gets a "⚠ Experimental" badge in the machines list. `public-src/index.html`, `public-src/components/machines-settings.js`, `public-src/style.css`, `public-src/i18n/*.js` (all 6, new `settings_machine_type_gaggimate`/`settings_machine_experimental_badge` keys).

### Changed
- **Breaking (data model only, not the API): `MAX_SHOT_ID` raised from 100,000 to 99,999,999** to make room for the multi-machine synthetic shot id scheme above. Existing shot ids (all well under the old ceiling) are unaffected.

## [1.122.0] – 2026-07-13

### Changed
- **Annotation panel now prefills grinder/grind setting/dose from the selected bean's own history, not the literal last shot.** Since beans get varied often, "↩ Clone last" and manual bean selection used to carry over whatever grinder/grind setting the chronologically previous shot happened to use — usually the wrong bean's settings. New `suggestGrindDoseForBean()` reuses the same bean-aware memory the Guided Dial-In wizard already maintains (best-scoring historical grinder+grind combo for the bean, falling back to `bean.knownGrindSettings`, falling back to that bean's own last shot), extended with a dose fallback from the bean's last shot since neither existing memory source tracks dose. Fires both on manual bean selection (`#annCoffee` change) and inside "Clone last"; drink type/recipe still come from the literal last shot since those aren't bean-specific. `public-src/views/shots/grind.js`, `public-src/views/shots/annotation.js`, `public-src/main.js`, `test/suggest-grind-dose.test.js` (new). Closes #332

## [1.121.3] – 2026-07-13

### Fixed
- **Marking a maintenance task done (or resetting grinder burrs) could count shots pulled earlier the same day, before the action, as "since" it.** `POST /api/maintenance/:task/done` and `POST /api/library/grinder/:id/reset-burrs` stored only a day-granularity date (`new Date().toISOString().split('T')[0]`), so `computeMaintenanceStats()`/`computeGrinderWearStats()` compared shots against UTC-midnight of that day instead of the actual moment the action happened — e.g. replacing the water filter at noon after already pulling shots that morning showed those pre-swap shots as "since replacement" instead of 0. Now stores the full timestamp (`new Date().toISOString()`); affects all maintenance tasks (descaling, backflush, grouphead, gaskets, waterfilter, grinder cleaning) plus grinder burr-wear tracking, since they share this calculation. Manual date-picker fields (roast date, purchase date, backdated maintenance log entries) are unaffected — they're intentionally day-only. `routes/maintenance.js`, `routes/library.js`, `test/db-routes.test.js`, `test/grinder-wear.test.js` (new regression tests). Closes #331

## [1.121.2] – 2026-07-13

### Fixed
- **In-app add-on update button returned 403 Forbidden.** `POST /api/update` calls `http://supervisor/addons/self/update` using the add-on's Supervisor token, but `config.yaml` only granted `homeassistant_api: true` (Core API access) — Supervisor management endpoints like `/addons/self/update` need `hassio_api: true`, which was never set. This means the self-update path (triggered from the GLP integration's own `update` entity in Home Assistant) has been non-functional since it was introduced; the direct Supervisor "Update" path in the HA Add-on Store always worked fine since it doesn't route through the add-on's own token. `config.yaml`. Closes #330

## [1.121.1] – 2026-07-13

### Fixed
- **CRITICAL: `saveOrders()` permanently deleted order history older than 7 days on every order action.** `lib/data.js`'s `saveOrders(orders)` used to `DELETE FROM orders` then reinsert only its argument array; every call site (place/accept/complete/decline/history-delete) passed it `loadOrders()` — the 7-day-filtered active view — so any single order mutation wiped the entire `orders` table down to that filtered subset, permanently losing any done/declined order older than 7 days from the database itself, not just from a view. This is why #321's fix (adding `findAll()` for the stats endpoint) didn't actually raise the customer-statistics totals after release — the older rows were already gone by the time it ran. Now delegates to `OrderRepository.saveAll()` (upsert-only, never deletes rows absent from its argument); the two routes that intentionally delete orders (`DELETE /api/orders/:id`, `DELETE /api/orders/history`) now call `OrderRepository.delete()` directly instead of relying on `saveOrders`' old destructive side effect. **There is no known way to recover order data already lost before this fix** — check any earlier `/api/backup` export for an unaffected snapshot. `lib/data.js`, `routes/orders.js`, `test/db-routes.test.js` (new regression test). Closes #327
- **Guided Dial-In wizard's grinder select had no dark-theme styling** (rendered as a plain white native dropdown) — `.lib-form-field input` was dark-themed but there was no matching `.lib-form-field select` rule. `public-src/style.css`. Closes #328
- **Bean → profile suggestion: #323's "fix" to the Decline Flow phase was itself a regression.** #323 assumed a "declining finish" needed a numerically-declining flow target and changed `target.start` from 0 to the Ramp phase's flow ceiling. Comparing against real exported profiles ("Sertão Decaf", hardware-verified score-98 shots, and "Adaptive") showed both real profiles have `target.start: 0` on this phase — the "Decline" in the name refers to the shot's pressure trend (a PRESSURE-controlled Ramp phase hands off to this FLOW-controlled phase, letting pressure fall naturally), not this phase's own flow-target curve. Reverted `target.start` to 0. The same real-profile comparison also reverted two other speculative additions that don't match either real profile — the Bloom phase's `pressureBelow: 1.5` adaptive stop (both real profiles use a plain fixed-time bloom) and the Ramp phase's flow-ceiling `restriction` (neither real profile has one) — and surfaced two genuine, real-data-grounded refinements: Ramp phase duration now branches 4s (gentle, matches Sertão Decaf) / 5s (else, matches Adaptive), and Decline Flow's `target.end` now branches 1.6 (gentle) / 2.5 (else), the same way `rampPressure`/`waterTemperature` already did. `public-src/profile-suggestion.js`, `test/profile-suggestion.test.js`. Closes #329 (root-caused by #323)

## [1.121.0] – 2026-07-13

### Added
- **Guided Dial-In wizard: grinder field is now a select of your library grinders** instead of free text — preselects the prefilled/known grinder (`prefill.grinderName` or the bean's known-grind-setting grinder), with an "Other…" option that reveals a free-text fallback for a grinder not yet in the library. Falls back to the previous plain text input when the library has no grinders at all. `public-src/views/dialin-wizard.js`, `public-src/main.js`, `public-src/i18n/*.js` (all 6). Closes #322

### Added
- **`POST /api/orders` accepts an optional `machine` field** (display-only name/slug), so the [GLP Order Card](https://github.com/mxkissnr/glp-order-card) can tag an order with which machine it's for in multi-machine setups. Stored on the order and returned as-is; not yet scoped against the machine registry's numeric ids (that wiring is a follow-up once `orders.machine_id`, added by the #317 migration, is actually read by this route). Omitting `machine` behaves exactly as before (`null`). `routes/orders.js`, `test/db-routes.test.js`. Supports glp-order-card #29

### Documentation
- **Marked the bean → profile suggestion and the Guided Dial-In wizard as experimental / work in progress** — both are usable but not finished (suggestions are a starting point, not a guarantee). Added a visible callout to their sections in `DOCS.md` and `DOCS.de.md` (kept in sync) and marked both rows in the `README.md` feature table. Closes #324

### Fixed
- **Bean → profile suggestion generated a broken final phase.** The "Decline Flow" phase had `target: { end: 1.6, curve: 'LINEAR', time: 25000 }` with no `target.start`, so the linear curve started from 0 and the phase rendered/ran as an ASCENDING flow ramp (0 → 1.6 ml/s) — the opposite of a declining finish (a declining finish counteracts falling puck resistance in the shot's second half). `target.start` now starts at the Ramp phase's own flow ceiling (its `restriction`: 2.0 gentle / 3.0 otherwise), avoiding a flow step between phases. Also fixed `globalStopConditions.weight` hard-coding a 2.2× dose multiplier whenever `brewRatio` was set at all instead of using its actually-parsed value (`recipe.coffeeOut` right above it already did) — now `coffeeIn * (ratio || 2)` consistently. `public-src/profile-suggestion.js`, `test/profile-suggestion.test.js`. Closes #323
- **Order queue age showed raw minutes forever** (e.g. "Vor 3904 Min" for an order almost three days old). `_orderTimeAgo()` (`public-src/views/orders.js`) now tiers the display: minutes under an hour, hours under a day, days beyond that. New `orders_ago_hours`/`orders_ago_days` i18n keys in all 6 languages. `public-src/views/orders.js`, `public-src/i18n/*.js`. Closes #320
- **Customer statistics ("Kunden-Statistik") silently capped at the last 7 days** despite being labelled lifetime totals. `GET /api/orders/stats` read from `loadOrders()` → `OrderRepository.findActive()`, which filters *done* orders older than `ORDERS_HISTORY_TTL_MS` (7 days) — correct for the live order queue, wrong for stats. Added `OrderRepository.findAll()` (no age filter) and a `loadAllOrders()` shim, used only by the stats endpoint; the live queue (`findActive()`) is unchanged. `lib/repositories/OrderRepository.js`, `lib/data.js`, `routes/orders.js`, `test/db-routes.test.js` (new case: a 30-day-old done order is now counted). Closes #321

## [1.120.0] – 2026-07-12

### Added
- **`origins[]` (multi-origin blend data) exposed on `GET /api/orders/active-beans`.** Since v1.99.0, beans support blend origins via `bean.origins[]` (`{code, percent?}`), but `LibraryService.getActiveBeans()` only ever returned the derived single-string `origin`, so the Order Card had no way to render a blend's multiple countries. The mapped bean object now also carries `origins` — the bean's own `origins[]` when set, otherwise a single-entry array built from the legacy `origin` string, or `[]` if neither is set. The existing `origin` field is unchanged, so older Order Card versions keep working exactly as before. `lib/services/LibraryService.js`, `test/db-routes.test.js`. Closes #316

## [1.119.2] – 2026-07-12

### Security
- **Three low-risk fixes from the Round 5 security+architecture audit.** (1) The `/api/restore` route's 50MB JSON body parser was registered before the auth middleware, so an unauthenticated caller could force a full parse of a large payload before being rejected with 401 — the two `express.json()` registrations in `server.js` now run after auth (the auth middleware only reads headers/path, never the body, so this is behavior-neutral for authenticated requests). (2) `lib/middleware/error.js` returned `err.message` verbatim to the client on every error including 5xx, which could leak internal details (paths, DB errors); 5xx responses now return a generic "Internal server error" while the real message still goes to the server log — 4xx messages (validation errors) are unchanged. (3) `CLAUDE.md`'s repo-structure section still described the frontend as single-file inline HTML, stale since the Vite (`public-src/`) migration — corrected to reflect `public-src/`/`public/`/`lib/`/`routes/`. `test/error-handler.test.js` (new) and `test/server-middleware-order.test.js` (new) cover both fixes directly. Closes #315

## [1.119.1] – 2026-07-12

### Added
- **Profile editor: two missing protocol fields made editable — `target.volume` and phase-level `waterTemperature`.** Both were already fully supported by the protocol/backend (`transitionSchema`'s `volume`, `phaseSchema`'s `waterTemperature`) but had no UI. `target.volume` (ml) now sits alongside the existing target duration field; phase `waterTemperature` (°C) sits alongside `restriction` as a phase-top-level override, separate from the profile-wide water temperature. Both are optional numeric fields — a blank input round-trips to the field being absent (`undefined`), not `0`, matching their `z.number().optional()` schema. Intentionally not plotted on the preview chart: a volume-based stop can't be meaningfully drawn on the time axis without a known flow rate. `public-src/views/library-profile-editor.js`, `public-src/i18n/*.js` (all 6), `test/library-profile-editor.test.js`. Closes #314

## [1.119.0] – 2026-07-12

### Added
- **Profile Dial-In wizard — iteratively improve a machine profile using real trial shots.** Sibling to the existing Guided Dial-In (grind) wizard, same session/candidate-confirm architecture, but tunes a machine profile's phases instead of a grind setting. Opened via a new 🎯 button on any profile in the Profiles tab's list. Each round: confirm the trial shot (never silently auto-matched — same reasoning as the grind wizard, a shot can be pulled for a guest mid-session), see its score, and pick how it tasted (balanced/sour/bitter/watery/channeling). The pick maps to a single concrete phase adjustment via `public-src/profile-dialin-convergence.js`'s symptom table (sour → lengthen Preinfusion or raise Ramp pressure; bitter → lower temperature/Ramp pressure/Decline duration; watery → lower ratio or raise Decline flow restriction; channeling → lengthen/raise the Preinfusion threshold), grounded in the new `coffee-expert` skill. Exactly one adjustment per round, step size halves on direction reversal for the same field (binary-search philosophy, mirroring `dialin-convergence.js`). Accepting a round PUTs the updated profile straight back to the machine before the next round starts waiting — the machine is always in sync with the session, no separate save step. Converges on two consecutive "balanced" picks, two consecutive scores ≥80, or a 6-round safety valve. **v1 deliberately does not parse `shot.profile.phases`** as the tuning signal — that field's shape is unverified against real hardware (raw REST history payload, never read by any existing code) — the objective `calcShotScore` plus the manual taste pick are the only signals used. `public-src/profile-dialin-convergence.js` (new), `public-src/views/profile-dialin-wizard.js` (new), `test/profile-dialin-convergence.test.js` (new), `public-src/views/library-profile-editor.js`, `public-src/state.js`, `public-src/main.js`, `public-src/index.html`, `public-src/style.css`, `public-src/i18n/*.js` (all 6). Closes #313

## [1.118.2] – 2026-07-12

### Changed
- **Flavor wheel: reverted to highlighting only a bean's own matched flavors, muting the rest — the full-poster-always-colored redesign from v1.118.0 wasn't actually what was wanted once seen live.** Only a bean's tasting notes (plus their ancestor categories) now render at full SCA/WCR color with a label and a glowing border; everything else is muted 35% toward the modal background, same behavior as before v1.118.0. Kept the two genuine improvements from the full-poster attempt: depth 2/3 labels still use ECharts' native `rotate:'radial'` placement (reads better than the old off-wedge leader-line overlay) and stay white-on-dark-outline for contrast — both now only apply to the handful of lit nodes instead of ~100 nodes, so there's no label-density problem to manage. `public-src/components/flavor-wheel.js`.

## [1.118.1] – 2026-07-12

### Fixed
- **Profile editor preview chart: pressure→flow phase transitions no longer look like a value crash, plus a phase carry-over bug.** Two stacked issues in the live preview chart added with #307. (1) `renderProfilePreviewChart` plotted PRESSURE phases (bar) and FLOW phases (ml/s) as a single line on one Y-axis with no unit distinction — a transition like 7 bar → ~1.6 ml/s read as the value crashing to near-zero, when it's actually just a different physical unit. Now rendered as two separate datasets ("Druck (bar)" / "Fluss (ml/s)", with a legend), each null outside its own phase's time range so no false connecting line is drawn across the other unit's segment. (2) `_synthesizeSeries` defaulted a blank `target.start` to `0` unconditionally; it now carries over the previous phase's resolved `target.end` when both phases share the same type (PRESSURE/PRESSURE or FLOW/FLOW) — a phase-type change or the first phase still falls back to `0`, since there's no sensible carry-over across a unit change. `_synthesizeSeries` is now exported for testing. `public-src/views/library-profile-editor.js`, `public-src/i18n/*.js` (all 6), `test/library-profile-editor.test.js` (new). Closes #312

### Changed
- **`profile-suggestion.js`: two data-quality gaps closed against real official Gaggiuino community profiles**, found while auditing the official community profile set (Adaptive Dark/Light Roast, Blooming Espresso, and others). The app's fixed 4-phase skeleton (Preinfusion → Bloom → Ramp → Decline Flow) is unchanged — only two parameters real community profiles consistently set were added: the Bloom phase now stops on `pressureBelow: 1.5` (residual puck pressure relaxed) in addition to the existing `time: 5000` safety-net timeout, making it genuinely adaptive as its name already implied; the Ramp phase now sets `restriction: gentle ? 2 : 3` — the flow safety ceiling (channeling protection) on a PRESSURE phase, staged the same way official Dark/Light Roast community profiles stage it (tighter ceiling for gentler/darker-roast profiles), reusing the existing `gentle` (decaf/natural) branch. `public-src/profile-suggestion.js`, `test/profile-suggestion.test.js`. Closes #312

## [1.118.0] – 2026-07-12

### Changed
- **Flavor wheel redesigned to match the real SCA/WCR poster: every segment always full-color and labeled, bean's own flavors highlighted via glow instead of dimming the rest.** Previously only a bean's matched ("lit") flavors were shown at full saturation with a label — everything else was darkened toward the modal background with no label at all, the opposite of the printed poster's look. `toSunburstData()` now always fills every segment with its real SCA/WCR hex color (`public-src/sca-flavor-colors.js`, unchanged); lit segments are called out instead via a thicker white border plus a matching glow (`itemStyle.shadowBlur/shadowColor`). Depth-1 (top category) labels are always shown; depth 2/3 switched from a custom SVG leader-label overlay with angular collision-avoidance (`public-src/flavor-wheel-labels.js`, removed — deleted along with its test) back to ECharts' native `rotate:'radial'` per-wedge labels, always shown, matching the poster's spoke-following outer-ring text. The overlay approach couldn't fit ~100 simultaneous horizontal labels around the wheel's circumference regardless of tuning (74 leaf labels alone need far more linear space than the ring provides); radial per-wedge placement sidesteps the problem entirely since each label only competes for space within its own wedge's angle, and the series' `minAngle`/`hideOverlap` gracefully drop only the labels on wedges genuinely too thin to hold legible text. A few real SCA/WCR colors are themselves near-white (jasmine, papery — the color evokes the ingredient); those wedges now get a darker divider instead of the usual white one, since white-on-near-white made them look like they bled into their neighbors. All labels are now uniformly white with a dark text outline (`textBorderColor`/`textBorderWidth`) rather than switching between black/white per wedge, which read as visually inconsistent — the outline keeps text legible even on the near-white fills. `public-src/components/flavor-wheel.js`, `public-src/style.css`. Closes #311

## [1.117.0] – 2026-07-11

### Added
- **Guided Dial-In wizard — a step-by-step "set grind → pull shot → evaluate → next grind" loop.** The existing dial-in view only ever offered passive advice on shots already pulled; this adds an active wizard modal that walks through the whole dial-in cycle until the shot converges. New pure `calcNextGrindSuggestion(rounds)` / `isConverged(rounds)` (`public-src/dialin-convergence.js`, unit-tested) implement a 25–32s extraction-time target band (mid 28.5s) with a ±1s dead zone, and a binary-search step size that starts proportional to how far off the first shot is and halves whenever the direction flips (overshoot), floored at 0.3 (below most grinders' resolution); convergence is declared on two consecutive in-band shots, two consecutive scores ≥80 within 0.5 grind units of each other, or a 6-round safety valve when nothing converges. Reuses the existing passive-advice building blocks (`calcBestGrindCombosForBean`, `_parseGrindNum`, `_miniShotChart` from `public-src/views/shots/grind.js`) for the starting-grind suggestion and shot preview rather than duplicating them. New wizard opens from a button in the Dial-In view header and from a new 🎯 button on bean cards in the Coffee Library (`start-dialin-from-bean`); the session (`S.dialinSession`, mirrored to `localStorage.glp_dialin_session` so a reload doesn't lose progress) tracks rounds by real shot id only — annotation data (grinder/dose/grind setting) is written through the existing `POST api/shots/:id/annotate` flow, no parallel write path. New shots are never auto-matched to a round: when a shot newer than the round's start time appears, the wizard shows it as a candidate with explicit "This is my dial-in shot" / "Not this one, still waiting" buttons, since normal (non-dial-in) shots can be pulled mid-session for guests. Each round shows the score, a mini shot chart, and the next suggested grind with an accept / override / end-session choice; a converged or manually-ended session can save the winning grind as `bean.knownGrindSettings` via new `POST /api/library/bean/:id/known-grind` (`upsertKnownGrindSetting` in `LibraryService.js`, matched by grinder name case-insensitive, capped at 10 entries), which then feeds back into the starting-grind suggestion for the bean's next dial-in. `public-src/dialin-convergence.js` (new), `public-src/views/dialin-wizard.js` (new), `test/dialin-convergence.test.js` (new), `lib/services/LibraryService.js`, `routes/library.js`, `public-src/state.js`, `public-src/views/dialin.js`, `public-src/views/library.js`, `public-src/main.js`, `public-src/index.html`, `public-src/style.css`, `public-src/i18n/*.js` (all 6). Closes #310
- **Grinder burr wear tracking — shots and grams ground since the last burr swap.** Independent of the existing calendar/shot-count-based cleaning maintenance system (`computeMaintenanceStats`): burrs dull with cumulative throughput, not calendar time, so this tracks it separately. New `burrsResetAt` field on the grinder object (defaults to `purchaseDate` on creation, or unset for "since always"). New `computeGrinderWearStats(grinder)` in `LibraryService.js` filters shots by annotated grinder name (case-insensitive) and, when set, by timestamp after `burrsResetAt`, summing `annotation.dose`. `GET /api/library` now embeds `wear: {shotsSinceBurrs, gramsSinceBurrs}` on each grinder. New `POST /api/library/grinder/:id/reset-burrs` marks a burr swap as done today. The grinder card in the Coffee Library now shows "🔩 N shots · X g/kg since last burr swap" with a "Burrs replaced" reset button (confirm-gated). `lib/services/LibraryService.js`, `routes/library.js`, `public-src/views/library.js`, `public-src/main.js`, `public-src/style.css`, `public-src/i18n/*.js` (all 6), `test/grinder-wear.test.js` (new). Closes #308
- **Machine profile editor — full visual phase editor in the Coffee Library, built on #306's backend API.** New "Profiles" tab lists machine profiles (`GET /api/machine/profiles`) with edit/delete; a new profile-editor modal (`.profile-editor-modal`) lets you build a profile's name, water temperature, recipe (dose/yield/ratio) and phases (name, type FLOW/PRESSURE/MANUAL, target start/end/curve/time, restriction, stop conditions, skip) using the same DOM-as-state row editor as the existing recipe-step editor, with a live preview chart (Chart.js) synthesizing a time series from the phase curves. A new "🎛 Create profile" button on bean cards opens the editor pre-filled with a profile suggestion derived from the bean: the app's own "Sertao Decaf" 4-phase structure (adaptive preinfusion → bloom → linear pressure ramp → declining-flow finish) is reused as a fixed skeleton (`public-src/profile-suggestion.js`, pure + unit-tested), with only temperature/target pressure/preinfusion duration/ratio varying by bean (decaf/natural process get a gentler, longer preinfusion, lower ramp pressure and lower brew temperature — porous pucks channel easily under a fast high-pressure hit). "Send to machine" confirms before POST/PUT-ing the profile and surfaces failures via a toast instead of failing silently. New `profileSchema` (Zod) validates the profile shape server-side before it reaches the machine's WebSocket write path. Also fixes a dead bug: `#recipeFormProfile`'s `list="profileList"` datalist never existed, so its autocomplete silently did nothing — it's now populated from the loaded machine profiles. `public-src/profile-suggestion.js` (new), `public-src/views/library-profile-editor.js` (new), `public-src/views/library.js`, `public-src/index.html`, `public-src/style.css`, `public-src/main.js`, `public-src/state.js`, `lib/validation/schemas.js`, `routes/system.js`, `public-src/i18n/*.js` (all 6), `test/profile-suggestion.test.js` (new). Closes #307
- **Machine profile create/update/delete — backend API only, no GLP UI yet.** The machine has no REST endpoint for writing profiles, only reading/selecting; create/update/delete only work over the machine's own WebSocket (`ws://<host>/ws`) with binary Protobuf messages, reverse-engineered from the machine's own web UI bundle and verified live against a real machine (all four operations round-tripped correctly). New `lib/gaggiuino-proto.js` (message schema, verbatim field numbers), `lib/gaggiuino-ws-client.js` (WS client), routes `GET/POST/PUT/DELETE /api/machine/profile[/:id]`. This is the backend layer only — no way yet to create/edit profiles from the GLP UI itself, that's a follow-up round. `lib/gaggiuino-proto.js` (new), `lib/gaggiuino-ws-client.js` (new), `routes/system.js`, `test/gaggiuino-ws-client.test.js` (new), `openapi.yaml`. Closes #306

### Fixed
- **Milk stock never deducted when assigning a drink to a shot annotation.** Two stacked bugs in the annotation-panel deduction path (added in #142): (1) `annotationSchema`'s `milkType` field required a `string`, but the frontend always sent it as `parseInt(...)` (milk ids are numeric) — every annotate call with a milk selected was rejected with a 400, silently breaking both the save and the deduction nested inside its success handler, even via the explicit "Speichern" button. (2) The debounced auto-save fired by every pill click never included `milkType` in its payload and never ran the deduction logic at all — since auto-save overwrites the full annotation row, relying on it (the primary interaction path) silently dropped the picked milk type and skipped the deduction entirely. Extracted a shared `_maybeDeductMilk()` gated on `drinkType` **or** `milkType` changing (not just `milkType`, which never re-fired on a new drink with the same milk) used by both save paths; `scheduleAutoSave()`'s payload now also carries `milkType` and `recipeId`. Verified end-to-end with a throwaway server + Playwright-driven annotation panel. `lib/validation/schemas.js`, `public-src/views/shots/annotation.js`, `test/milk-deduct-gate.test.js` (new). Closes #309

## [1.113.5] – 2026-07-10

### Fixed
- **Mobile: shot score now pinned top-right, export buttons left-aligned with the title.** Follow-up to #301's mobile header overlap fix. The score badge sat inline before the export buttons, pushing the button row's start position around depending on wrap; it's now absolutely positioned top-right of `.sprofiler-header`, and the button row starts its own line, flush-left with the title/subtitle above it. `public-src/style.css`. Closes #305

## [1.113.4] – 2026-07-10

### Added
- **Flavor wheel: leader-line-style labels for depth 2/3, fixing label collisions on multi-flavor beans.** Depth 2/3 (mid/outer ring) labels used to render radially rotated inside their own wedge (`label.rotate: 'radial'`, `show: !!lit`); when a bean had several simultaneously matched neighboring flavors (parent+child, siblings under the same subcategory, or 3+ at once) their in-wedge text collided, and which flavors collided was unpredictable per bean since only lit nodes get labels at all. Native depth 2/3 labels are now suppressed (`show:false`; depth 1's 9 top categories are untouched — wide wedges that practically never collide) in favor of a transparent SVG overlay drawn directly over the ECharts canvas. New `layoutLeaderLabels()` (`public-src/flavor-wheel-labels.js`, pure and unit-tested) does generic collision avoidance so it works for any combination of active flavors, not just specific known-colliding pairs. Wedge geometry for the overlay is read straight from ECharts' actual computed sunburst layout, so label positions always match the real rendered wedges, including after zooming into a branch. `public-src/flavor-wheel-labels.js` (new), `public-src/components/flavor-wheel.js`, `public-src/style.css`, `test/flavor-wheel-labels.test.js` (new). Closes #299
- **Flavor wheel: angular label distribution + horizontal depth-1 labels.** (1) The collision-avoidance layout no longer splits labels into a fixed left/right hemisphere and stacks them into a column — when a bean's active flavors clustered in one quadrant, every label piled into a single column while the rest of the circle stayed empty. It's now a circular relaxation: each label claims an angular half-width and, on collision, is nudged sideways along the arc away from its neighbor (with wraparound at ±π), so labels spread around whatever arc they actually cluster in. (2) Depth-1 category labels ("Süß", "Nussig / Kakao", etc.) turned out to still be tangentially rotated by ECharts' sunburst default — unreadable for longer names on wedges away from 12/6 o'clock. `levels[1]` now sets `label:{rotate:0, overflow:'break', width:64}` — labels are always horizontal and long names wrap onto a second line. `public-src/flavor-wheel-labels.js`, `public-src/components/flavor-wheel.js`, `test/flavor-wheel-labels.test.js`. Closes #302

### Changed
- **Flavor wheel: replaced leader-line connectors with color-swatch labels, matching the real SCA/WCR poster.** The real poster has no connector lines at all — label-to-segment association there is purely by color: a small colored square sits directly before each label's text. `renderLeaderOverlay()` no longer draws a leader line or anchor dot; instead a small colored swatch (filled with the segment's own color) sits directly before each label's text, moving together with it to the position computed by the (unchanged) angle-based collision layout. `public-src/components/flavor-wheel.js`. Closes #303

## [1.112.0] – 2026-07-10

### Added
- **Installable PWA, rebuilt with server-side Ingress gating.** PWA support (manifest + service worker for "Add to Home Screen" / standalone install) was removed entirely in v1.102.1 after the v1.102.0 service worker broke the live shot graph in the HA Companion App, which loads GLP through HA Ingress inside an embedded WebView. This version adds it back with a structural fix instead of relying on client-side detection: `server.js` already reliably tells genuine Ingress requests apart from direct/LAN requests (Supervisor-internal IP + `X-Ingress-Path` header, the same check the API-token auth bypass uses); a new `isIngressRequest()` helper and an `index.html`-serving route (ahead of `express.static`) now use it to inject `<link rel="manifest">` only for non-Ingress requests. `main.js` only calls `navigator.serviceWorker.register()` when that manifest link is actually present in the page, so the Companion App's WebView — which never receives the link — never registers the service worker at all; the bug class that broke production last time cannot recur through this path. The service worker itself (`public-src/public/sw.js`) is deliberately minimal: it caches only the app shell (the document + built `/assets/` bundles), network-first with cache fallback so updates always win when online, and returns immediately without touching the cache for anything under `/api/` — the exact request pattern (`/api/system/status` polling for the live view) the old SW's interception is suspected to have broken. New `test/pwa-gating.test.js` boots the real server against a throwaway data dir and issues genuine HTTP requests (not mocked req/res) to prove the gating end-to-end. `server.js`, `public-src/main.js`, `public-src/public/manifest.json` (new), `public-src/public/sw.js` (new), `test/pwa-gating.test.js` (new). Verified via automated integration tests and a real headless-browser (Playwright) session against the live server, confirming the gating logic end-to-end — but **not yet manually confirmed against a real Home Assistant Companion App session**, since no real Supervisor/Ingress proxy is available outside production. If the live shot graph misbehaves in the Companion App after updating, please open an issue immediately. Closes #297

### Fixed
- **Flavor wheel: overlapping depth-1 labels when two adjacent top categories were both lit.** When two neighboring categories were lit at once — e.g. a bean with flavors from both "Süß" and "Nussig / Kakao" — the wrapped two-line text of one could visibly overlap the other's, since ECharts' global `hideOverlap` doesn't reliably catch collisions introduced by `overflow:'break'` line-wrapping. Reduced depth-1 label font size from 13 to 11 — verified via Playwright against the real rendered canvas (measuring each label's actual on-screen bounding box) across 2, 4, and all 9 simultaneously-lit top categories: no overlap in any case. `public-src/components/flavor-wheel.js`. Closes #304
- **Mobile: large empty-looking area between the tab bar and the shot header.** The shot header's title block used `flex:1;min-width:0`, which let it shrink almost to nothing instead of ever wrapping onto its own row — on narrow (~390px) viewports the title/subtitle text got squeezed into a ~60px-wide sliver and visually overlapped the score badge and export buttons, reading as a big empty dark gap directly under the tab bar. The mobile media query now forces both header children to `flex: 1 1 100% !important`, so the title always gets the full row width and the score/buttons row wraps cleanly onto its own line below it. `public-src/style.css`. Closes #301
- **README incorrectly described Gaggiuino as open-source.** Removed the incorrect claim; Gaggiuino is not open source as of 2026-07-10. `README.md`. Closes #300

## [1.111.2] – 2026-07-10

### Fixed
- **Newest shot didn't appear without a manual reload if you weren't on the Shots tab.** `loadData()` (`public-src/views/shots/index.js`) was only triggered on initial page load, a manual sync click, shot deletion, and — only when the Live view had been open — 4s after brew end (`views/live.js`). The global 30s status poller (`updateStatus`, `public-src/components/status.js`) only refreshed the status dot/banner/power button, never the shot list, so a shot finished while on the Library or Analytics tab stayed invisible until a manual page reload. `updateStatus()` now tracks the server-reported shot count (`/api/status` → `shotCount`) across polls and calls `window.loadData()` whenever it increases, regardless of the active tab. `public-src/components/status.js`. Closes #296
- **"Imported from X" bean-library text wasn't a clickable link to the source.** Each imported bean's `lib_imported_from` line (`public-src/views/library.js`) rendered the domain as plain text even though the bean already carries a `sourceUrl` field captured during URL import. The domain now links to `bean.sourceUrl` (new tab, `rel="noopener"`) when present, falling back to plain text otherwise. `public-src/views/library.js`. Closes #296

## [1.111.0] – 2026-07-10

### Added
- **Flavor wheel: real SCA/WCR poster colors + colored outer-ring labels.** The flavor wheel sunburst (`public-src/components/flavor-wheel.js`) previously computed segment fills procedurally (`hslFor`: evenly-spaced pastel hues per top-level category), which didn't resemble the real SCA/WCR Coffee Taster's Flavor Wheel (2016) artwork the taxonomy is already modeled after. New `public-src/sca-flavor-colors.js` maps all 111 `FLAVOR_WHEEL` node ids to their real hand-picked hex colors (105 matched directly by English label against the MIT-licensed `hc-oss/coffee-flavor-wheel` color dataset; the 6 nodes that are our own extensions beyond the strict official wheel — apricot, stone_fruit, mandarin, lemonade, hay_straw, meaty_brothy — fall back to their resolved parent color). Matched segments now render their true color; unmatched segments are blended toward the modal background (new `muteHex()` in `flavor-match.js`) instead of the old flat-desaturated gray, so the full wheel still hints at its real hues. The outermost (depth-3) ring's labels now sit outside their wedge in text colored to match it — mirroring the real paper poster — lightened via a new `labelHexFor()` helper when the real color is too dark to read against the dark modal background (e.g. blackberry, molasses); depth 1-2 labels keep their existing white/near-black on-wedge styling. `hslFor` and the now-unused per-category `hue` field (`flavor-data.js`) were removed as dead code. `public-src/sca-flavor-colors.js` (new), `public-src/flavor-match.js`, `public-src/flavor-data.js`, `public-src/components/flavor-wheel.js`, `test/flavor-match.test.js`. Closes #293

## [1.110.0] – 2026-07-09

### Added
- **Manual enable/disable toggle for beans in the Coffee Library, independent of stock.** Previously a bean's "active" status for the order card's bean picker was purely stock-derived (`getActiveBeans()`, `lib/services/LibraryService.js`, filtered by remaining stock only) — there was no way to keep a bean in stock but temporarily exclude it from ordering without deleting it. A new `bean.enabled` boolean field defaults to enabled when absent (backward compatible with every pre-existing bean — checked via `!== false`, never `=== true`); a new `POST /api/library/bean/:id/toggle-active` route flips it. In the Coffee Library, each bean card gets a new eye/eye-off toggle button (next to edit/delete) — disabling a bean dims the card and adds a "Deaktiviert"/"Disabled" badge, while the bean stays fully visible and editable; only its presence in `/api/orders/active-beans` changes. `getBeansInfo()` (used by the Lovelace Shot Card to describe beans referenced by past shots) is deliberately **not** gated by `enabled` — it's a lookup, not an "offer for selection" list. `lib/sanitize-bean.js`, `lib/services/LibraryService.js`, `routes/library.js`, `public-src/views/library.js`, `public-src/main.js`, `public-src/style.css`, `public-src/i18n/{de,en,it,fr,es,nl}.js`. Closes #292
- **Coffee species field, separated from Varietät/cultivar.** The Coffee Library's "Varietät" field previously mixed botanical species (Arabica, Robusta, Blend) into the same free-text list as actual cultivars (Bourbon, Geisha, Typica, Caturra, SL28, ...) — but e.g. Red Bourbon is also an Arabica, so the two concepts aren't equivalent. A new "Spezies" field is a constrained `<select>` (unset / Arabica / Robusta / Liberica / Blend), placed next to Varietät in the bean form and shown on the bean card, following the same pattern as the existing Röstung (`roastType`) dropdown. `VARIETY_SUGGESTIONS` (`public-src/constants.js`) is now a pure cultivar list — Arabica/Robusta/Blend removed. Manual-entry only, like roast type — no import parser extracts species separately. A one-shot idempotent boot migration (`migrateVarietyToSpecies()`, `lib/services/LibraryService.js`) moves existing beans whose `variety` exactly matches (case-insensitively) "arabica", "robusta", or "blend" into the new `species` field and clears `variety`; anything else (e.g. "Red Bourbon", "Heirloom") is left untouched. `public-src/constants.js`, `public-src/index.html`, `public-src/views/library.js`, `lib/sanitize-bean.js`, `lib/services/LibraryService.js`, `routes/library.js`, `lib/validation/schemas.js`, `server.js`, `public-src/i18n/{de,en,it,fr,es,nl}.js`. Closes #291

### Fixed
- **Coffee World Map: horizontal lines cutting across the whole map, from countries whose 110m outline crosses the antimeridian.** Russia's Arctic archipelago ring and Fiji's ring each wrap from ~180°E to ~180°W; `topojson.feature()`'s conversion doesn't cut rings at the date line, so the two far-apart points ended up connected by a straight line spanning the full map width. `buildWorldMap()` (`public-src/views/analytics.js`) now runs every feature's geometry through `splitAntimeridianRing()` before registering the map: rings with an interior seam crossing (Russia, Fiji) are split into separate polygons, each closed independently; a ring whose *own* closing edge crosses the seam (a circumpolar coastline like Antarctica's, which sweeps through every longitude) is closed by routing along the map border via the nearest pole instead of cutting straight across. New `test/world-map-antimeridian.test.js`. Known minor residual: a ring with more than two seam crossings (e.g. Russia's Far East near Chukotka) can still show a faint diagonal artifact confined to that corner — full general-purpose antimeridian polygon clipping wasn't in scope for this rendering-quality fix. Closes #290

## [1.109.0] – 2026-07-08

### Added
- **Generic bean-import fallback improvements: roaster/price from OpenGraph, body-text scan, duplicate-import warning.** `parseOpenGraph()` (`lib/import-generic.js`), the last-resort tier of the 3-tier generic import fallback for shops not in the built-in provider registry, now reads `og:site_name` as a roaster fallback and `og:price:amount`/`product:price:amount` into `price_eur` (mirroring `parseJsonLd()`'s `offers.price` handling). When the `og:description` text is thin (under 80 characters, or yields neither an origin nor a flavor hit on its own), it now also scans the visible page body — preferring a `<main>`/`<article>` container when present, capped at 5000 characters — for origin/flavor keywords, merging any newly-found hits with (never discarding) what the meta-only pass already found. Separately, importing a URL now checks the parsed bean against the existing library (`findDuplicateBean()`) for an exact source-URL match or a case-insensitive name+roaster match, surfacing a non-blocking "⚠ May already be in your library: …" warning next to the existing "please double-check" import-method hint — the user can still proceed (e.g. a new bag of the same bean). Beans now optionally carry a `sourceUrl` field (set on import, editable nowhere else) to make the URL-based check possible. `lib/import-generic.js`, `lib/sanitize-bean.js`, `routes/import.js`, `routes/library.js`, `public-src/views/library.js`, `public-src/state.js`, `public-src/index.html`, `public-src/style.css`, `public-src/i18n/{de,en,it,fr,es,nl}.js`. Closes #289
- **Click-to-enlarge shot photo; shot photo on the share card.** The round shot-photo thumbnail in the annotation panel now opens a fullscreen lightbox on click (new reusable `public-src/components/lightbox.js`: dark overlay, image scaled to fit via `object-fit: contain`, closeable via backdrop click, close button, or Escape) — wired to `#annPhotoThumb`, reusing the already-cached blob URL so the image isn't fetched twice. Separately, `generateShareCard()` (`lib/card.js`) now renders the shot photo — when present — as a small circular avatar in the hero section, positioned left of the origin stamp chip and bean headline (photo → origin chip → bean name), loaded the same defensive way as the GLP logo so a missing/corrupt file never breaks card generation; omitting a photo renders identically to before, with no reserved dead space. `public-src/components/lightbox.js`, `public-src/views/shots/annotation.js`, `public-src/main.js`, `public-src/style.css`, `public-src/i18n/{de,en,it,fr,es,nl}.js`, `lib/card.js`. Closes #287

### Fixed
- **Machine-unreachable banner could stay stuck visible even with a full shot history.** The v1.107.0 fix required `S.shots.length === 0` for the banner to show, but two issues let it get stuck showing anyway: (1) in `public-src/main.js`'s init sequence, `loadData()` (which populates `S.shots`) wasn't awaited before the first `updateStatus()` call, so on page load the banner could be shown before shots finished loading, with correction only happening on the next 30s poll; (2) `updateStatus()` (`public-src/components/status.js`) wrapped its whole body in one `try { ... } catch (e) {}`, with `updateMachineBanner()`/`updateOnboardingPanel()` called near the end — an exception anywhere earlier in the function (a missing DOM element, a malformed response) silently skipped those calls on every single poll, so a recurring error left the banner stuck indefinitely even though `S.shots` was correctly populated. Fixed by awaiting `loadData()` before the first `updateStatus()` call, moving `updateMachineBanner()`/`updateOnboardingPanel()` to run immediately after the status response is parsed (before the more fragile DOM code that follows), and having `loadData()` (`public-src/views/shots/index.js`) re-evaluate the banner itself (`updateMachineBanner()` now accepts no argument and reuses the last known `S.machineReachable`) as soon as shots finish loading, instead of waiting up to 30s for the next poll. Closes #288

## [1.108.0] – 2026-07-08

### Fixed
- **Photo upload UX: zoom/pan crop editor, custom file-picker button, oval thumbnail on mobile.** The shot/bean/grinder photo upload flow had three issues reported after the previous round: (1) the round thumbnail auto-cropped via `object-fit: cover` with no user control over which part of the photo shows — a new reusable crop editor (`public-src/components/image-crop.js`, vanilla JS + `<canvas>`, no new dependency) opens on file selection with zoom (range slider, mouse wheel, pinch) and drag-to-pan (Pointer Events, mouse + touch), a live circular or rounded-square guide matching the destination thumbnail shape, and Apply/Cancel; Apply exports a 480×480 JPEG blob that feeds into the existing upload endpoints unchanged. (2) The native `<input type="file">` rendered the browser's default button in all three upload spots — replaced with a hidden input triggered by an app-styled `.lib-open-btn` button (`#annPhotoPickBtn`, `#beanFormImagePickBtn`, `#grinderFormImagePickBtn`). (3) `.shot-photo-thumb` was missing `flex-shrink: 0`, so on narrow flex rows it rendered as an oval instead of a circle — fixed to match `.shot-thumb`/`.lib-bean-thumb`/`.lib-grinder-thumb`, which already had it. `public-src/index.html`, `public-src/main.js`, `public-src/views/shots/annotation.js`, `public-src/views/library.js`, `public-src/style.css`. Closes #286

## [1.107.0] – 2026-07-08

### Added
- **Batch/lot number per coffee bag.** Roasters assign a batch/lot number ("Chargennummer") per production run, which can differ between bags of the same bean bought at different times — so it's tracked on the bag object (`bean.bags[].batchNumber`), not on the bean itself. Editable in the bean form (synced to the currently active bag, same as roast date/stock) and in the "+ New bag" form when logging a new delivery; shown in the bag history list and, for the active bag, alongside the bean's other extra details. Manual-entry only — the Hoplo import parser doesn't expose a batch/lot number, so there's no import wiring. `routes/library.js`, `public-src/views/library.js`, `public-src/index.html`. Closes #285

### Fixed
- **Machine-unreachable banner no longer shows for established users when the machine is simply powered off.** The persistent top banner in `updateMachineBanner()` (`public-src/components/onboarding.js`) triggered on `status.machineReachable === false` alone, so it fired on every failed live-poll — including the normal case of turning the espresso machine off between brews — showing a "first-run setup" banner to users with months of shot history. Now requires `S.shots.length === 0` as well, matching the condition the first-run onboarding panel already used, so the banner only appears for a genuine first-run/misconfigured state (shot history is persisted in SQLite and survives restarts, so an empty count reliably means "never successfully set up"). Closes #284
- **Coffee World Map: shot-count gradient replaced with flat presence fill; overlapping point labels now auto-hide.** Country fill previously used a `visualMap`-driven gradient keyed on shot count (`value: Math.max(d.shots, maxShots * 0.15)`), which read as an intensity scale rather than a simple "coffee comes from here" indicator. Countries with any origin data now get a flat `--accent-to` fill (`value: 1`, `itemStyle.areaColor` on the `map` series); the `visualMap` legend is removed. The tooltip (shot count, bean list) is unchanged. Also added `labelLayout: { hideOverlap: true }` to the `effectScatter` series so bean labels for closely clustered origins (e.g. multiple Brazilian beans near São Paulo) no longer stack into garbled overlapping text. `public-src/views/analytics.js`. Closes #283

## [1.106.0] – 2026-07-08

### Added
- **Best grinder+grind-setting combo per bean in the Coffee Library.** Each bean card now shows, when there's enough data, which grinder + grind setting produced its best-scoring shots (e.g. "Best combo: Niche Zero @ 18 · Ø score 92"). `calcBestGrindCombosForBean(beanName, allShots)` in `public-src/views/shots/grind.js` generalizes the existing single-shot `calcComparativeGrindAdvice` comparison logic to aggregate a bean's entire shot history, grouping by (grinder, grind setting rounded to the nearest 0.5) and averaging `calcShotScore` per group; a group needs at least 3 shots to be shown (fewer makes the average too noisy to trust), and only the single best combo is surfaced per bean to keep the card uncluttered. Rendered in `public-src/views/library.js`. Closes #281
- **Attach a photo to a shot.** Each shot can now have a photo (e.g. the cup/crema) uploaded from the shot detail view — shown as a small circular thumbnail in the sidebar shot list and a larger one above the upload control in the annotation panel, plus a remove button. Backend mirrors the existing bean/grinder photo upload pattern: `POST`/`GET`/`DELETE /api/shots/:id/image`, storing the file via `ImageService.saveUploadedImage('shot-', ...)` under the shared `BEAN_IMAGE_DIR` (the `'shot-'` prefix keeps it from colliding with bean/grinder images of the same numeric id) and the extension inside the shot's existing JSON `data` blob — no schema migration needed. `routes/shots.js`, `lib/repositories/ShotRepository.js` (`setImage`/`clearImage`), `public-src/components/sidebar.js`, `public-src/views/shots/annotation.js`, `public-src/bean-image.js`. Closes #279

### Changed
- **Share card redesign.** The Instagram share card (`lib/card.js`) used a generic black/white theme unrelated to the app's own look, forced weight (~20-50g) and temperature (~90-96°C) onto one shared 0-100 axis so the weight line barely used a third of the chart height, and stretched the shot graph to fill the full 9:16 Story format, distorting it. Now: bean name is the headline (not the near-identical profile name), with a small origin-country stamp when resolvable, a score-tier contextual phrase ("Herausragender Shot" / "Solider Shot" / …), and a star rating row; weight and temperature each get their own axis scale; the shot graph stays roughly square even in Story format, with the freed-up space centered as breathing room instead of stretching or leaving a single dead gap; palette, chip styling (origin stamp, legend, "Made with GLP" footer pill) and the score badge's progress ring now match the app's own dark/amber theme (`public-src/style.css` tokens) instead of a separate brand, with no drop-shadow/glow anywhere. Closes #282
- **Coffee World Map visual redesign.** The Analytics world map used a generic green instead of the app's amber/orange accent, always framed the entire globe even when bean data was clustered in a couple of regions, hid the shot-count color legend, and only showed bean info on hover. Now reads `--accent-from`/`--accent-to` live via `getComputedStyle` for scatter points and the choropleth gradient (so it follows whichever theme/accent color is active), shows the `visualMap` legend styled for the dark UI, auto-frames the initial camera on a bounding box computed from the countries/points that actually have data (`computeMapBoundingView()`, capped so a single country doesn't zoom in absurdly far; `roam: true` still lets you pan/zoom manually afterward), always-visible labels on scatter points that have at least one shot logged, and a darker map background so land reads more clearly against ocean. `public-src/views/analytics.js`. Closes #278

## [1.105.0] – 2026-07-07

### Added
- **First-run onboarding and demo mode.** New users whose Gaggiuino controller isn't reachable at `machine_host` now see a dismissible banner naming the configured host, plus (when the database has no shots yet) a first-run onboarding panel in the Shots view with setup steps and a **"Load demo data"** button. Demo mode seeds a static sample dataset (~12 shots with plausible curves and ratings, 3 sample beans including a blend using `origins[]`, 1 recipe) via `POST /api/demo/seed` (refused unless the database is empty), so Shots/Analytics/flavor-wheel views can be evaluated before connecting real hardware. A "Demo mode" badge with an "End demo" button (`POST /api/demo/end`) removes exactly the seeded rows, tracked via the existing `kv` table (no schema migration needed). Backend: `lib/demo-seed.js` (pure dataset module), `lib/services/DemoService.js`. `lib/state.js` gained `machineReachable`/`lastMachineError`/`lastMachineSuccess`, set on every real HTTP call to the machine (`lib/sync.js`, `lib/poll.js`); `machineReachable` and timestamps are exposed unauthenticated on `/api/status`, `lastMachineError` stays in the existing authenticated-only `sensitive` block alongside `machineHostname`. The add-on's default `machine_host` changed from `gaggia.intern` to the more neutral `gaggiuino.local`. Closes #274
- **Bean import now works with any shop, not just 3 hardcoded German roasters.** The old `routes/import.js` if/else host chain (kaffeebraun.com, hoppenworth-ploch.de, elbgold.com) is now a provider registry (`lib/import-providers.js`); a new settings panel in the Library view (gear icon next to "🔗 URL") lets you disable individual built-ins and add your own Shopify shop domains, persisted via the `kv` table (`lib/repositories/ImportSettingsRepository.js`). For any shop not in the registry, a generic fallback chain now runs automatically: (1) guess the Shopify product-JSON endpoint (`<url>/products/<handle>.js`) that every Shopify storefront exposes, reusing the existing variant/price extraction; (2) parse `<script type="application/ld+json">` `Product` markup; (3) fall back to `og:title`/`og:image`/`og:description` meta tags, running the existing flavor-keyword and origin-country extraction on the combined text. `lib/import-generic.js` holds the 3 fallback parsers. The import result now shows which method produced the data, with a hint to double-check fields for anything other than a built-in parser. SSRF hardening (`lib/ssrf-guard.js`) got stricter to match: the route is now https-only, and every fetch — including each redirect hop, since arbitrary hostnames are now fetched instead of 3 known ones — resolves the hostname and rejects private/loopback/link-local/CGNAT address ranges before connecting. Closes #275
- **API Token setting in Settings view.** Already-authenticated sessions now see the app's API token under Settings → API Token, with a copy-to-clipboard button — needed to configure `glp_token` for the Order Card in direct-URL mode now that `/api/token` no longer hands the token to unauthenticated LAN callers (see Fixed below). Closes #276

### Fixed
- **`/api/token` trusted any RFC1918 address, handing the full API token (including `/api/restore` access) to any device on the LAN or Docker bridge with zero authentication.** `isPrivateIp()` matched all of `10.0.0.0/8`, `192.168.0.0/16` and `172.16.0.0/12` — far broader than intended, since only the HA Supervisor's own internal network actually needs this trust level. Narrowed to loopback + `172.30.0.0/16` (the same boundary `server.js`'s ingress bypass already used), now shared via `isSupervisorIp()` in `lib/helpers.js`. The HA integration is unaffected — it already authenticates via its Supervisor Bearer token, not the private-IP path. Other direct-URL integrations (e.g. the Order Card) now get the token from the new Settings → API Token panel instead. Closes #276
- **CI didn't run tests or a build check.** `.github/workflows/build.yaml` only builds Docker images on release. Added `.github/workflows/test.yaml`, running `npm test` and `npm run build` on every push to `dev`/`main` and on pull requests. Also fixed `package.json`'s `version` field, which had been stuck at `1.2.4` while `config.yaml`/`lib/constants.js` moved on; a new `test/version-sync.test.js` now fails CI if the three drift apart again. Closes #277

## [1.104.3] – 2026-07-07

### Fixed
- **Container no longer runs as root.** The runtime stage had no `USER` directive; the process ran as UID 0 by default. Fixed via the standard HA add-on pattern instead of a plain `USER` line: the container still starts as root (needed to `chown` the `/data` bind mount, since HA installs don't guarantee it's owned by a specific UID), then immediately drops to the unprivileged `node` user (built into the `node:20-slim` base image) via `gosu` before the actual Node process ever runs. Added `docker-entrypoint.sh`. Closes #271

### Fixed
- **Auth middleware failed open if the API token couldn't be loaded.** `server.js`'s auth gate had `if (!state.apiToken) return next();` — a disk error preventing the token from loading/generating at startup would have let every request through unauthenticated instead of being denied. Only an edge case (`loadOrCreateApiToken()` always runs before `app.listen()` in the normal path), but fail-open is the wrong default for an auth check. Now returns 503 instead. Closes #272

## [1.104.1] – 2026-07-06

### Fixed
- **Security audit round: 3 findings closed.** (1) `/api/restore` only structurally validated `shots[]` — `coffee_library` and `annotations` were persisted without the same sanitizers the regular POST/PUT bean/grinder/recipe/annotate routes apply, so a crafted backup could inject unsanitized strings that later render in the frontend. Extracted the bean/grinder/recipe field sanitizers from `routes/library.js` into a shared `lib/sanitize-bean.js` (used by both the regular routes and restore now, instead of drifting duplicates), and restore annotations now go through `annotationSchema.safeParse()` like the regular annotate route. Closes #268. (2) The import product-page fetch (`routes/import.js`) checked the host allowlist only against the initial URL — axios followed redirects by default, so a 30x from an allowed shop domain (or MITM over the plain `http:` this route also allows) could point the fetch at an internal address without re-validation. Added `maxRedirects: 0` and a `maxContentLength` cap, matching the hardening `ImageService.fetchBeanImage` already had. Closes #269. (3) `npm audit` flagged 3 production-dependency vulnerabilities (`form-data` high/CRLF-injection, `undici` high/TLS-bypass, `js-yaml` moderate/DoS) plus 2 dev-dependency ones (`vite`, `vitest`) — all fixed via `npm audit fix` / non-major version bumps within the same major line. `npm audit` now reports 0 vulnerabilities. Closes #270.

## [1.104.0] – 2026-07-06

### Changed
- **Flavor wheel: only the matched path gets a label now, not every segment.** The v1.103.0 redesign made every category/subcategory/descriptor fully colored and labeled at all times to match the real SCA/WCR wheel's look — in practice that buried the handful of segments that actually mattered for a given bean under dozens of overlapping labels, distinguishable only by bold text and a slightly brighter border. Now only a bean's matched flavors and their ancestor categories (`markLit`'s existing lit-chain) get a label and full color saturation; everything else stays a narrow, desaturated, unlabeled sliver — the wheel's full shape is still there for reference, but stops competing with the matches for attention. `hslFor()` in `flavor-match.js` gained an optional third `lit` parameter (default `true`, so existing 2-arg callers are unaffected). Closes #265

## [1.103.1] – 2026-07-06

### Fixed
- **Flavor wheel modal could scroll on mobile/PWA, and still had a redundant close button.** The modal inherited `.guided-maint-modal`'s `overflow-y:auto`, so on short viewports the whole modal — including the interactive chart — scrolled as one block, which is broken UX for a drag/click chart. The wheel canvas now flexes to fill exactly the remaining space instead of forcing an outer scrollbar, and the unmatched-flavors chip list gets its own small scrollable area instead of pushing the modal past the viewport. Also removed the bottom "Schließen" button added in #263 — the ✕ in the header and tap-outside-to-close already cover it, and reaching a button below a non-scrolling chart wasn't reliable either. Closes #264

## [1.103.0] – 2026-07-06

### Added
- **Flavor wheel: redesigned to match the real SCA/WCR wheel's look** — after several rounds of readability feedback, every category, subcategory and descriptor now stays fully colored and labeled all the time (previously only top categories and actual matches were labeled, everything else dimmed to near-invisible) — the wheel is a legible reference chart again, not a sparse highlight diagram. Matches now stand out via bold text and a brighter border instead of graying out everything around them. Outer-ring labels switched from tangential (curved, lying along the ring) to radial (spoke-pointing, tilt-your-head-to-read) — the original wheel's signature look. `hslFor()`/`labelColorFor()` in `flavor-match.js` simplified accordingly (no more `dimmed`/`lit` branching on color, just depth-based contrast). Closes #257 (finally) — for real this time, confirmed against the actual SCA/WCR reference.

### Fixed
- **Self-healing cleanup for the v1.102.0 zombie service worker** — the v1.102.1 revert removed the service worker server-side, but a client that had already registered it (e.g. the HA mobile companion app) kept running the old, broken one regardless — unregistering the server's own registration call does nothing for a worker a browser already has active. `main.js` now unconditionally calls `getRegistrations()` + `unregister()` on every load, so any still-affected client self-heals the next time it opens the app, no manual cache-clearing needed. Closes #261
- **Comparative grind-advice toggle ("▸ N Vergleichsshots") did nothing** — the button has carried `data-action="toggle-comp-grind"` since it was introduced, but that action was never added to the delegated click handler in `main.js`, so tapping it was a no-op; reported as "can't open the comparison shots anymore". Closes #262
- **Flavor wheel modal had no reachable way to close it on mobile** — the only close control was a button below the (possibly tall, touch-interactive) chart, requiring a scroll past it; reported as getting stuck in the wheel. Added a visible "✕" in the modal header and tap/click-outside-the-modal-to-close. Closes #263

## [1.102.2] – 2026-07-06

### Fixed
- **Version housekeeping for the v1.102.1 rollback.** The manual revert + version bump only updated `config.yaml`, leaving `lib/constants.js`'s `GLP_VERSION` at the old `1.101.0` — the running app would have reported the wrong version. Synced both, and backfilled the changelog entry and a GitHub issue (#260) for the regression, since the emergency rollback understandably skipped that paperwork.

## [1.102.1] – 2026-07-06

### Fixed
- **Reverted the v1.102.0 installable-PWA service worker — it broke the live shot graph in the Home Assistant mobile companion app.** v1.102.0 added `manifest.json` + a service worker so "Add to Home Screen" would give a standalone app instead of a bookmarked tab. In production this broke the live shot graph inside the HA companion app, which loads GLP through HA ingress — most likely the service worker's fetch interception misbehaving inside that embedded ingress WebView (the live view just polls `/api/system/status` every second via plain `fetch()`, not a persistent stream, so this isn't a streaming-response issue). Separately, the PWA goal wasn't even fully met on a real device either: Android Edge over the LAN's plain `http://` address only offered "Add to shortcut," never the full "Install app" — expected, since service workers (and Chromium's full install criteria) require a secure context, which a plain-HTTP LAN address never is. Reverted entirely (`manifest.json`, `sw.js`, the registration in `main.js`, and the "Install as an app" docs section) back to v1.101.0 behavior. See #260.

## [1.101.0] – 2026-07-06

### Added
- **dev-stats: real per-model pricing + rendered charts** — `scripts/dev-stats.mjs` shipped every model price as `null` (by design — "fill in your own rates"), so `DEVELOPMENT.md`'s cost section had shown "unknown" since it was introduced in v1.98.0. `scripts/dev-stats.pricing.json` now ships filled in with blended (3:1 input:output) USD/1M-token rates for the models that actually show up in this repo's history (Sonnet 4.6, Opus 4.8, Fable 5, Sonnet 5 — the last at its introductory rate through 2026-08-31), so the estimate renders a real illustrative figure by default; still fully overridable with your own plan/API rates. The script also renders two small dark-theme PNG charts via `@napi-rs/canvas` (commits-per-repo, Claude-model-breakdown-by-commits) into `docs/dev-stats/`, embedded in the generated `DEVELOPMENT.md` and linked from the root README. Closes #258

## [1.100.0] – 2026-07-06

### Added
- **Flavor wheel: click/tap-to-zoom with breadcrumb navigation** — the wheel was still hard to read even after v1.99.0's contrast/anti-overlap fix, because the matched wedges were simply too small at the default zoomed-out scale (reported: a two-ring flavor label overlapping into the neighboring wedge). Tapping or clicking any wedge with sub-flavors now zooms into it (fills the whole circle, giving matched labels real room), and a breadcrumb bar above the chart ("Overview › Category › Subcategory") jumps back to any ancestor — identical behavior on touch and with a mouse, no gesture discovery needed. If a bean's matched flavors all fall under a single branch (the common case), the wheel opens already zoomed there instead of the full 9-category overview. Outer-ring labels (depth 2/3) now rotate tangentially instead of radially, which reads better on thin wedges; a hover/tap tooltip covers any label still hidden by anti-overlap. New pure helpers (`parentIdOf`, `pathToNode`, `nodeById`, `findAutoZoomTarget`) live in `flavor-match.js` alongside the existing color helpers so the zoom-target logic stays unit-testable. Modal and canvas are also bigger (560→680px / 420→560px caps). Closes #257
- **Cosmetic**: the flavor wheel's "Cancel" button now reads "Close" — it's a read-only view, canceling never made sense there. Closes #257

## [1.99.0] – 2026-07-06

### Added
- **Flavor wheel translated into all 6 UI languages, plus a readability fix** — the wheel's category/flavor labels only ever had DE/EN text; users on IT/FR/ES/NL saw everything forced to English. All ~60 nodes in `flavor-data.js` now have translations in all 6 languages, and matching works regardless of which language a bean's flavor tags were entered in. Also fixed low-contrast label text (was hardcoded white regardless of the segment's actual background lightness — light pastel segments at the outer rings could be hard to read) and added anti-overlap label options for crowded rings. `FLAVOR_ALIASES` (German colloquial terms) stays German-only for now; equivalent alias tables for the 4 new languages are backlog. Closes #256
- **Import price picker for shops with multiple sizes** — `priceFromProduct()` only ever read Shopify's arbitrary "default" variant price, so an import could silently record the wrong price for whatever bag size you actually track as stock. `GET /api/import/url` now returns distinct size variants (deduped by price+weight, since a size and e.g. grind type are usually separate Shopify option dimensions) when a product genuinely has more than one; the import flow shows a "which size did you buy?" picker before filling the form, and the chosen variant's price and weight populate price_eur and stock_g together so they can't mismatch. Single-variant products (and kaffeebraun, which has no Shopify variants at all) are unaffected. Closes #253
- **Blend (multi-country) bean origins with optional per-country weighting** — beans now support an `origins[]` chip array (mirrors the flavor tags UI) instead of a single country, so a Brazil/India blend can be represented properly. Single-origin vs. blend is derived from the array length, not a separate field. Each origin chip has an optional %-weight field; the Analytics world map now attributes a blend's shots proportionally across all its origin countries (weighted by percent when set, split equally when not). elbgold's origin-detection heuristic now recognizes up to 3 distinct countries as a genuine blend instead of discarding anything with more than one country mention. The legacy singular `origin` field is kept (derived as `origins[0]`) for backward compatibility with the order/shot card APIs; existing beans are migrated automatically on startup. Closes #252

### Fixed
- **Roast freshness badge no longer lingers after a bean's stock is depleted** — the badge was computed purely from the roast date, with no reference to whether the bean actually still had stock. A fully (or over-)consumed stock-tracked bean kept showing "this bean is N days old" as if it were still in the hopper. Beans without stock tracking at all keep showing the badge unconditionally, as before. Closes #255
- **Bean QR code generation no longer fails silently** — `toggleBeanQR()` called `QRCode.toCanvas()` with no callback/`.catch()`, so any encoding failure (most likely QR data-capacity exceeded — `bean.notes` can be up to 1000 characters, and umlaut-heavy German text roughly triples in length once percent-encoded) became an unhandled promise rejection: the canvas stayed blank with no error ever shown. Added `.catch()` handling, a conservative notes truncation before encoding, and `errorCorrectionLevel: 'L'` for more capacity headroom. The encode/decode logic moved to `public-src/glp-qr.js` so it's unit-tested directly. Closes #254
- **Beans can now have a photo uploaded manually** — auto-import (via the shop's product image URL) is fire-and-forget and its failure is invisible: a redirect bounce, unexpected content-type or timeout leaves the bean with no photo and no indication anything went wrong (reported as "hoplo bean image not showing"). `POST /api/library/bean/:id/image` (mirrors the v1.98.0 grinder photo upload route) lets you upload a photo directly from your device as a fallback — same content-type whitelist and size cap, no URL fetch involved. Closes #251
- **Elbgold import now finds tasting notes even without a "Noten von ..." sentence** — some product descriptions describe taste in free prose under a "Sensorik" heading instead of the one sentence pattern the parser looked for, silently returning no flavors. Added a fallback keyword scan (`lib/flavor-terms.js`, a small curated German cupping-term list) over the prose following a Sensorik/Geschmack/Aromen heading, used only when the primary pattern finds nothing. Best-effort, same as the rest of elbgold's free-text extraction. Closes #250

## [1.98.0] – 2026-07-06

### Added
- **README screenshots + `scripts/screenshots.mjs`** — regenerates `docs/screenshots/*.png` (Shots, Library, Flavor Wheel, Analytics world map, Maintenance, Dial-in) by booting a throwaway instance (its own tmp data dir and port, never touching `/data` or 8099), seeding demo beans/grinder/shots, and driving a headless Chromium (Playwright) through each view. README now embeds a preview; the GitHub wiki (Coffee-Library, Analytics, Usage, EN+DE) links the same images. Also fixes two stale `gaggiuino-profiler-integration` wiki links (now `glp-integration`) that an earlier docs pass missed. Closes #242
- **`scripts/dev-stats.mjs` generates `DEVELOPMENT.md`** — an honest activity snapshot across all 4 GLP repos (this app + glp-integration + glp-lovelace-card + glp-order-card): commit counts, timeline, Claude co-author breakdown by model, and a clearly-labeled rough cost estimate. There's no real per-session token usage available anywhere, so the cost figure is derived from changed-line counts and an editable `scripts/dev-stats.pricing.json` price table that ships with every price set to `null` — it reports "unknown" rather than presenting a fabricated number as fact. Run on demand, not wired into CI. Closes #249
- **Manual brew recommendation fields on beans** — `brewTempC` (80-100°C), `brewRatio` (free text, e.g. "1:2.2"), `brewTimeS` (5-300s) and `brewNotes`, shown on the bean card only when at least one is set. Manual-only: checked kaffeebraun.com, hoppenworth-ploch.de and elbgold.com and none expose structured brew parameters per product (elbgold only links to a generic, non-per-bean brew guide page). Closes #248
- **Grinders get burr type, purchase date and a photo** — the grinder form and card gain `burrType` (free text with suggestions) and `purchaseDate` fields, plus a directly-uploaded photo (there's no URL import for grinders like beans have): `POST /api/library/grinder/:id/image` accepts the raw image bytes via `express.raw()`, validated against the same content-type whitelist and size cap as bean images, stored as `grinder-<id>.<ext>` so it can never collide with a bean image filename in the same directory. Closes #247
- **Shots sidebar groups older months, collapsibly** — shots older than the current calendar month now collapse into a "Month YYYY" section (same collapse pattern as the bean bag history), while the current month stays a flat list. Only applies when sorted by "Newest" — score/rating/duration sorting keeps the flat list since month-grouping wouldn't make sense there. Closes #245

### Fixed
- **Milk stock now actually deducts on order completion and hides when empty** — order completion never touched `lib.milks[]`; the only deduction path was a disconnected shot-annotation flow a barista completing orders through the queue never hit. Order completion now deducts a menu item's configured milk amount from the matching milk (by name, case-insensitive) when it's completed. A new 🥛 "use milks" toggle on menu items (mirroring the existing 🫘 bean toggle) sources variants from the active milk library instead of manual chips, and `GET /api/orders/active-milks` (mirrors `/api/orders/active-beans`) excludes milks that are out of stock. Closes #246
- **CSV/.shot/backup exports work on mobile now** — `downloadCSV()`, the `.shot` export and `downloadBackup()` used a bare `Blob` + `<a download>` + `click()` pattern with no fallback, which mobile Safari and in-app/PWA browsers are known to silently swallow. All four export call sites (including the already-working share-card PNG button) now go through a shared `shareOrDownloadBlob()` helper: prefer the native Web Share sheet when the platform supports sharing files, respect a user-cancelled share, and fall back to the anchor-click download (still the right choice on desktop) when sharing isn't available or fails for another reason. Closes #244
- **Orders customer stats no longer split the same customer into multiple cards** — `GET /api/orders/stats` grouped completed orders by the raw, only lightly-sanitized `customer` string, so "Max", "max" and "Max " (case/whitespace variants of the same person) each got their own stats card. Grouping now uses a normalized key (trimmed + lowercased); the displayed name is whichever spelling appeared most recently. Closes #243

## [1.97.0] – 2026-07-06

### Added
- **Structured tasting notes (flavors)** — beans get a `flavors[]` tag list with a chips input in the form (Enter/comma adds, ✕ removes, Backspace on empty input removes the last chip; max 20 tags, deduped). Imports fill it automatically: kaffeebraun aroma properties and Hoppenworth & Ploch Geschmack lists become tags (qualifiers like "(Filter)" stripped) instead of a notes blob — the notes field stays free for personal notes. A startup migration moves the aroma segment of previously imported beans into flavors (shape heuristics protect personal notes; manual beans are never touched). Flavor chips render on the bean card and `beans-info` exposes `flavors` for the cards. Closes #233
- **Roast profile field** — beans carry `roastType` (espresso / filter / omni) as a select in the form and a blue badge next to the bean name. Imports derive it from the shop tags (Hoppenworth & Ploch and elbgold): espresso tag → espresso, filter tag → filter, both → omni. `beans-info` exposes it for the cards. Closes #234
- **Growing region + automatic geocoding** — beans get a `region` field (form input; the Hoppenworth & Ploch import stores its Herkunft district there instead of the notes). After saving, the backend resolves "region, country" to coordinates via Nominatim (fire-and-forget, custom user agent, ≥1.1 s request spacing, kv-cached including misses) and stores them as `bean.location` — the interactive world map places bean points there. Changing the region re-geocodes; hosts without internet simply keep the country-level fallback. Closes #235
- **Import provider: elbgold.com** — the URL import now also accepts Hamburg roaster elbgold's Shopify product pages. Since elbgold ships no structured spec table (just German prose), extraction is best-effort: tasting notes from a "Noten von …" sentence, growing region from a "Herkunft – …" heading, origin country by scanning the whole description for exactly one coffee-growing country name (`findCountryInText` in `lib/coffee-countries.js` — ambiguous/multi-country text stays unmapped), roast profile from the Espresso/Filter shop tags, decaf from the title. The Shopify product-JSON rewrite (`shopifyJsonUrl`) is now shared between Hoppenworth & Ploch and elbgold. Closes #236
- **Coffee flavor wheel** — a 🎡 button on beans with tasting notes opens a sunburst chart of the coffee flavor hierarchy (structure after the SCA/WCR Coffee Taster's Flavor Wheel, 2016 — our own derived data with German + English labels, no original artwork used) with the bean's matched flavors and their ancestor categories highlighted, everything else dimmed. Matching goes exact label → German alias table (`Zartbitterschokolade` → dark chocolate, `Nougat` → hazelnut, …) → word-boundary containment (`getrocknete Aprikose` → apricot), diacritics-insensitive; unmatched flavors are listed as plain chips below the wheel. Rendered with ECharts (already loaded for the world map); the matching logic lives in `flavor-match.js`, framework-free and unit-tested independently of the DOM. Closes #238
- **Bean image from shop imports** — when a bean is imported with a product image (kaffeebraun `og:image`, Hoppenworth & Ploch / elbgold `featured_image`), the app downloads it once server-side and shows it as a thumbnail on the bean card and large in the flavor-wheel modal. Hardened against SSRF: the image host must exactly match an import host or `cdn.shopify.com`, redirects are not followed, the body is capped at 1.5 MB, and only image content types are accepted; the filename is derived from the bean id, never the URL. Served through an authenticated endpoint and rendered via blob URLs (CSP `img-src` gains `blob:`). The image file is removed when the bean is deleted. Closes #239
- **Bean rating on the library card** — a star row (average of that bean's shot ratings, joined by name case-insensitively, same precedent as the stock math) plus the shot count shows on beans with at least one rated shot. Purely computed, no manual rating field. Closes #240
- **Six more bean fields**: altitude (m, clamped 0-3000), importer, harvest, price (€), producer and certification — form inputs, card display (only rendered when set), and import mapping where the shop provides it: Hoppenworth & Ploch's "Auf einen Blick" block supplies importer and harvest exactly, altitude and price come from best-effort prose/Shopify-price extraction on both hoplo and elbgold. Producer and certification are manual-only (no reliable source in any import). Closes #241

### Changed
- **Interactive world map** — the Statistics origin map now runs on Apache ECharts instead of chartjs-chart-geo: scroll/pinch to zoom, drag to pan, and each bean shows as a pulsing point at its geocoded region (or a jittered country centroid as fallback) alongside the shot-count choropleth. The vendored topojson is unchanged, converted client-side via topojson-client; both libraries come from the CDN with the same offline guard and empty state as before. Closes #237

## [1.96.1] – 2026-07-05

### Fixed
- **Legacy imported beans get their structured fields filled automatically** — beans imported before 1.96.0 carried "Herkunft: X" and "Aufbereitung: Y" as free text in the notes (the structured fields did not exist yet). An idempotent startup migration extracts mappable origins into the origin field and processing into the process field, removing the fragments from notes, so existing beans appear on the world map without re-entering data. The ", ," artifacts the old import join produced from empty aroma spans are cleaned along the way, and the kaffeebraun parser now filters empty spans before joining. Closes #232

## [1.96.0] – 2026-07-05

### Added
- **`GET /api/library/beans-info`** — read-only bean metadata endpoint (id, name, roaster, origin, variety, process, active-bag roast date, decaf; no stock math, not behind the orders guard) for external consumers. The Lovelace shot card v2.13.0 uses it to enrich the shot's bean line with origin flag, variety and roast age. Documented in `openapi.yaml`. Closes #231
- **Guided maintenance walkthroughs** — the backflush and descaling cards gain a "Guide" button that opens a step-by-step checklist (blind basket, 5×10 s pressure cycles, rinse …; mix, pump, soak 20 min, flush …). The done button unlocks once every step is ticked and logs the task through the existing mark-done flow. All step texts localized in the 6 UI languages. Closes #230
- **Brew-ratio hint in the grind advice** — when the shot duration is fine but the brew ratio (final weight / annotated dose) falls outside the classic espresso window (1:1.8–1:2.2), the advice line now shows the actual ratio as an informational hint instead of a plain "grind ok". Since yield is machine-stopped this is dose/yield guidance, deliberately not a grind direction. Along the way the ok-branch's hardcoded German text now uses the `grind_ok` i18n key. Closes #229
- **Low-stock push notification** — when a shot annotation brings a bean's remaining below 100 g, the barista device (the same `baristaNotifyService` used for order and preheat notifications) gets a one-time localized push ("Lucky Punch: nur noch ca. 84 g übrig — nachbestellen?"). The notified flag is stored per bag, so opening a new bag re-arms the notification automatically. Threshold hoisted to `LOW_STOCK_THRESHOLD_G` in `lib/constants.js`. Closes #228
- **Roast freshness badge in the library** — every bean card now shows a compact age badge ("12d") next to the name, colored by the same freshness windows as the annotation panel's degassing tracker (degassing < 4 d, almost 4–6 d, peak 7–21 d, fading 22–35 d, old > 35 d), based on the active bag's roast date. The date parser accepts both DD.MM.YYYY (form) and YYYY-MM-DD (bags/imports). Closes #227
- **Coffee world map in Statistics** — a new Analytics section renders a choropleth world map of your coffee origins: countries are colored by shot count (joined shots → bean → origin country by bean name, same precedent as the stock math), and beans with an origin but no shots yet still light up. Tooltips show flag, localized country name, shot count and the bean names. Rendered with chartjs-chart-geo (CDN, CSP-allowed); the world topojson ships with the app (`countries-110m.json`, world-atlas) so no external data request is needed. Offline hosts or an empty library show a hint instead of a broken chart. Closes #226
- **URL import from hoppenworth-ploch.de** — the 🔗 URL import now also accepts Hoppenworth & Ploch product URLs. It reads the shop's structured Shopify product JSON (no HTML scraping) and fills name, roaster, tasting notes, origin country (mapped from the "Name - Land" title), growing region (kept in notes), variety, processing and the decaf flag for DECAF products. Import parsing moved to `lib/import-parsers.js` with fixture-based tests; the kaffeebraun import now also fills the variety field. Closes #225
- **URL import fills the structured origin and processing fields** — single-country `Herkunft` values from kaffeebraun.com product pages are mapped to the ISO origin code (reverse lookup over German + English country names via `Intl.DisplayNames`, plus aliases like Hawaii); blends ("Brasilien, Indien") keep the previous notes behavior. `Aufbereitungsart` now lands in the processing field instead of the notes. Closes #224
- **Structured bean origin, variety and processing** — the coffee library bean form gains three new fields: **origin** as a country picker over ~46 coffee-growing countries (stored as ISO 3166-1 alpha-2 code, displayed with flag emoji and country name localized via `Intl.DisplayNames` — no translation maintenance), **variety** (free text with suggestions: Arabica, Robusta, Geisha, Bourbon, …) and **processing** (Washed, Natural, Honey, Anaerobic — previously a ghost field only fillable via API). All three render in the bean list line and flow into `/api/orders/active-beans` (`variety` is new there) for the order card. Non-ISO origin values are rejected server-side; the structured code is the join key for the upcoming origin world map. Closes #223

### Fixed
- **Maintenance log showed the raw grinder ID instead of the grinder's name** (e.g. "Grinder 1779521986327" instead of "Kingrinder K6") — log entries only store the internal task key `grinder_<id>` and the frontend label merely stripped the prefix. `getMaintenanceLog()` now enriches grinder entries with `grinderName` from the coffee library (the same enrichment the maintenance cards already use), and the log renderer prefers it; deleted grinders keep the previous fallback label. Closes #222

## [1.95.0] – 2026-07-03

### Added
- **Bean descriptions for the order card** — `/api/orders/active-beans` now includes each bean's customer-facing description data from the coffee library (`notes` = taste notes, `origin`, `process`), so the order card can show customers what characterizes a coffee. The endpoint is now also documented in `openapi.yaml`. Closes #220

## [1.94.5] – 2026-07-03

### Fixed
- **Empty beans were still offered in the order card** — `/api/orders/active-beans` only checked `stock_g > 0`, i.e. the initial bag weight, while the library view computes the real remainder (stock minus the summed annotated doses of matching shots since the active bag was opened). A fully consumed bag (0 g left, "Reorder" badge showing) therefore stayed orderable. The remainder is now computed server-side with the same semantics (`LibraryService.computeBeanRemaining`), sold-out beans are filtered out, and each active bean reports its `remaining` grams. Closes #219

## [1.94.4] – 2026-07-03

### Fixed
- **Restoring a backup from file did nothing** — the "Restore from backup" label carried `data-i18n` while containing the hidden `<input type="file">` as a child; the first `applyTranslations()` run replaces the node's `textContent` and thereby deleted the file input from the DOM, so clicking the button had no effect. The translated text now lives in its own `<span>`, and a regression test asserts that no `[data-i18n]` element in `index.html` contains child elements (the `<b>` inside `empty_desc` was cleaned up along the way). Closes #218

## [1.94.3] – 2026-07-03

### Fixed
- **Four routes still read/wrote the frozen legacy JSON files instead of SQLite**, causing real data loss since the migration: `/api/status` counted shots from the stale `shots.json` (the HA `shot_count` sensor was stuck at the migration snapshot), order completion looked up the latest shot id in the stale file (order→shot links pointed at old shots or `null`), the `orderedBy` customer attribution was written to `annotations.json` while all reads come from the DB (silently lost), and grinder deletion removed its maintenance entry from `maintenance.json` instead of the DB (orphaned rows). All four call sites now go through `ShotRepository`/`LibraryService`; the dead legacy `*_FILE` constants were removed. Closes #217
- **With `enable_orders: false` (the default) the whole app 404'd**: the orders guard was an unscoped `router.use()`, which runs for every request passing through the router — `/api/status`, backup, import and even the static frontend (all mounted after the orders router) were swallowed. The guard is now scoped to `/api/orders`. Closes #221

## [1.94.2] – 2026-07-02

### Fixed
- **Shot detail view stayed in the previous language after switching UI language** — the Chart.js legend (pressure/flow/weight/temperature + target lines) and the grind-advice message are built once via `t()` when a shot is rendered; they're drawn to canvas/computed text, not scanned by `applyTranslations()`, so a language switch while a shot was already open left them frozen. `setLang()` now also rebuilds the open shot view (`window.updateView()`) when the shots tab is active. Closes #216
- **Phase-tag chips, compare-shots title and "Unknown Profile" fallback were hardcoded German**, bypassing the i18n system entirely (unlike the chart's own phase overlay bands, which already used `phase_preinfusion`/`phase_extraction` correctly). Wired to existing/new translation keys (`compare_title`, `profile_unknown`) across all 6 languages. Closes #216
- **Sync button's rate-limit message** fell back to hardcoded `'Warten …'` when the server didn't return an error string — now uses the new `please_wait` key. Closes #216

## [1.94.1] – 2026-07-02

### Fixed
- **Critical: a single malformed shot in a restore could wipe existing data** — `POST /api/restore` explicitly allowed shots with a missing `timestamp` to pass validation, then wiped `shots`/`annotations`/`trash`/`blocklist` in a transaction that committed *before* the reinsert loop ran outside any transaction. Since `timestamp` is `NOT NULL`, a reinsert failure left the library empty with no way back. Wipe and reinsert are now one atomic transaction (any failure rolls back everything), validation rejects missing/non-numeric timestamps outright, and the error response now names the specific offending shot instead of a generic message. Added defensive `?? null` fallbacks in `ShotRepository` and the legacy JSON migration path as well. Closes #215
- **Backup download 401'd for any client not proxied through HA ingress** — the download button was a plain `<a href="api/backup">`; a native anchor navigation can't attach the `X-GLP-Token` header, so any access outside HA Supervisor ingress (e.g. a direct LAN URL) got a raw `{"error":"Unauthorized"}` instead of a file. Now fetches through the same token-aware `apiFetch()` used elsewhere and triggers the download from the resulting blob. Closes #215
- **Several UI strings never translated regardless of selected language** — the "Live Shot" heading, the Live view's idle-state heading, the CSV/.shot export button tooltips, and the share-card button tooltip were never wired into the i18n system (`live_title` existed but was unused; the others had no key at all). Added the missing `data-i18n`/`data-i18n-title` attributes and the new `machine_ready`, `export_csv_title`, `export_shot_title` and `share_card_tooltip` keys to all 6 language files. Closes #215

## [1.94.0] – 2026-06-30

### Added
- **Order card: hide sold-out bean items** — menu items with `useBeans: true` no longer appear in the customer order card when all active beans have stock = 0. They reappear automatically once stock is replenished. Closes #213
- **Library: inline bean stock editor** — an "Adjust stock" button next to the remaining-stock display lets you correct or override the current bag's weight (g) without opening a new bag. Calls `PUT /api/library/bean/:id` and syncs the active bag. Closes #214
- **Orders: presence-aware broadcast** — open/closed shop notifications are only sent to recipients whose HA person entity is currently `home`. Recipients with no person mapping are always notified. Closes #215

---

## [1.93.0] – 2026-06-28

### Changed
- **Always open newest shot on startup** — the app now always selects the most recently recorded shot when loaded, instead of restoring the last viewed shot. Closes #212

## [1.92.1] – 2026-06-27

### Fixed
- **Share card: GLP logo missing** — `icon.png` was not copied into the Docker runtime image. Added `COPY icon.png ./` to the Dockerfile runtime stage.
- **Format picker dropdown always visible** — `.card-fmt-menu` was missing `display: none`, so the dropdown appeared expanded on page load. Fixed in CSS.
- **DOSIS row duplicated in stats** — DOSIS → YIELD · RATIO appeared in both the card header and the stats grid. Removed from the stats grid (header is sufficient). Closes #211

## [1.92.0] – 2026-06-27

### Added
- **Share card format picker** — the Teilen button now opens a dropdown with two format options: "Quadrat (1:1)" (1080×1080, same as before) and "Story (9:16)" (1080×1920, optimised for Instagram Stories with a taller chart area). The API endpoint accepts `?format=story` or `?format=square`. Closes #208
- **Share card redesign** — black/white theme matching the GLP UI: GLP logo in header, DOSIS line (dose → yield · ratio · duration) below profile name, phase chips (Preinfusion / Extraktion in blue / orange) at the top of the chart area, two-column stats section (DRUCK, PUMPENFLUSS, TEMPERATUR left; GEWICHT, GEWICHTSFLUSS, DAUER, DOSIS → YIELD · RATIO right) with row separators. Closes #210

### Fixed
- **Phase labels overlapping** — "Preinfusion" / "Extraktion" labels now only render when their respective chart zone is wide enough (> 90 px), preventing overlap on shots with very short preinfusion phases.

## [1.91.1] – 2026-06-26

### Fixed
- **Share card: text invisible** — `GlobalFonts.loadSystemFonts()` returned 0 on headless Linux (no fontconfig paths registered). Switched to explicit `GlobalFonts.registerFromPath()` for Liberation Sans / DejaVu Sans with multi-path fallback. All text (GLP header, score, profile, metadata, footer) now renders correctly. Closes #205
- **arm64/armv7 Docker builds failed with EBADPLATFORM** — `npm install @napi-rs/canvas-linux-arm64-gnu` was rejected on the x64 builder because npm validates `cpu` field against the host. Fixed by adding `--force` to bypass the platform check during cross-compilation. Closes #205
- **Share card redesign** — Cleaner layout matching GLP UI style: score badge with ring glow, Liberation Sans font (bundled via `fonts-liberation` in runtime image), header with shot ID + date, larger chart area, metadata in pill cards. Closes #205

## [1.91.0] – 2026-06-26

### Added
- **Shot share card** — new `GET /api/shots/:id/card` endpoint renders a 1080×1080 PNG image of the shot: score badge, pressure curve with glow, profile name, bean, dose/yield/ratio/duration and GLP branding. A **Teilen** button in the shot detail toolbar triggers a native share sheet on mobile (Web Share API) or downloads the PNG on desktop. Powered by `@napi-rs/canvas` (pre-built N-API binaries, no system Cairo needed). Closes #204

## [1.90.4] – 2026-06-26

### Fixed
- **aarch64 Docker build** — QEMU crashed with `SIGILL` (Illegal Instruction) when Alpine's `g++` used SVE2 instructions the emulator doesn't support. Switched base image from `node:20-alpine` to `node:20-slim` (Debian) and restructured the Dockerfile to use `--platform=$BUILDPLATFORM` for all build/install stages. A dedicated `prod-deps` stage cross-compiles `better-sqlite3` natively on amd64 using `aarch64-linux-gnu-gcc` / `arm-linux-gnueabihf-gcc` for each target arch — no QEMU emulation involved. The runtime stage only copies pre-built artifacts. Closes #200

## [1.90.3] – 2026-06-26

### Fixed
- **Critical: JSON→SQLite migration failed on first start** — the `orders` table was declared with `id INTEGER PRIMARY KEY`, but order IDs are strings (`ord_…`). SQLite threw `datatype mismatch`, rolled back the entire migration, and left the database empty. Added `fixSchema()` to detect and repair the wrong column type at startup (safe: the table is always empty when this runs since migration never completed). Also hardened the `trash` migration to coerce legacy non-integer `deleted_at` values. Closes #198

## [1.90.2] – 2026-06-26

### Fixed
- **Critical: all data appeared missing** — after the Clean Architecture refactor (v1.89.0), `lib/data.js` was stripped to machine-config helpers only, but `routes/orders.js`, `routes/library.js`, `routes/system.js` and `lib/preheat.js` still imported `loadOrders`, `loadLibrary`, `loadMenu`, `loadOrdersSettings` etc. from it. Every one of those calls threw `TypeError: X is not a function`, making orders, library and menu endpoints return errors. Data was always safe in SQLite — only the function exports were missing. Closes #196

## [1.90.1] – 2026-06-26

### Fixed
- **Mobile UX** — larger touch targets on annotation panel: stars padded to ~44px tap area, drink/milk pills min-height 40px, Save button full-width and stacked on mobile (≤768px). Chart height reduced to 240px on small phones (≤480px) to give annotation panel more visible room. Closes #194

## [1.90.0] – 2026-06-26

### Added
- **Coffee bean dropdown** — the coffee field in the annotation panel is now a `<select>` populated from the bean library instead of a free-text input. Custom names not in the library are preserved as a trailing option. Closes #192

### Changed (Architecture)
- **Frontend module split** — `public-src/views/shots.js` split into `utils.js`, `grind.js`, `annotation.js`, `charts.js`, `index.js` with a barrel re-export for tree-shaking and cleaner ownership boundaries. Closes #191

## [1.89.1] – 2026-06-26

### Fixed
- Docker build failure on Alpine: `better-sqlite3` native addon now compiles correctly (added `python3 make g++` as virtual build packages, removed after install to keep image lean)

## [1.89.0] – 2026-06-26

### Changed (Architecture)
- **SQLite persistence** — 15 flat JSON files replaced by `better-sqlite3` (WAL mode, indexed queries, atomic writes). Existing data migrates automatically on first start.
- **Repository layer** — `lib/repositories/` abstracts all storage: `ShotRepository`, `LibraryRepository`, `OrderRepository`
- **Service layer** — `lib/services/` holds all business logic with no direct I/O: `ShotService`, `LibraryService`, `OrderService`
- **Zod validation** — schemas at all API boundaries (`lib/validation/schemas.js`), generic middleware in `lib/middleware/validate.js`
- **Centralized error handling** — `lib/middleware/error.js`, consistent `{ error }` JSON responses
- **Vitest** — 11 unit tests for score calculation and Zod schemas (`npm test`)

## [1.88.1] – 2026-06-26

### Fixed
- Recipe dropdown in annotation panel now matches the visual style of all other input fields (dark background, themed border, Figtree font)

## [1.88.0] – 2026-06-26

### Added
- **Recipe → Shot linking:** shots can now be linked to a library recipe via a new "Rezept" dropdown in the annotation panel. The selector is hidden when no recipes exist. Each recipe card in the Library now shows a shot count badge and average score across all linked shots (Closes #183)

## [1.87.3] – 2026-06-26

### Security
- **L1:** Pinned all npm dependencies to exact versions — removes implicit auto-upgrade risk from `^`-ranges (Closes #180)
- **L2:** `getOpenApiSpec()` now catches `readFileSync` errors and returns `{}` instead of crashing the process when `openapi.yaml` is missing (Closes #181)

## [1.87.2] – 2026-06-26

### Security
- **M1:** Removed all `onclick`/`oninput`/`onchange` inline event handlers from the frontend — replaced with `addEventListener` wiring and `data-action` event delegation; `'unsafe-inline'` removed from `script-src` in the Content-Security-Policy header (Closes #171)

## [1.87.1] – 2026-06-25

### Security
- **H1:** `/api/status` no longer exposes `machineUrl`, `machineHostname`, `lastSyncError`, or `switchEntity` to unauthenticated callers — sensitive fields are only included when a valid `x-glp-token` is present (Closes #177)
- **H2:** `/api/debug/machine` is now gated behind `NODE_ENV !== 'production'` — the endpoint is unavailable in production builds (Closes #178)
- **H3:** Import URL validation now rejects non-HTTP(S) protocols (`ftp://`, `javascript://`, etc.) in addition to the existing hostname allowlist check (Closes #172)
- **M2:** `/api/token` endpoint now enforces a rate limit of 10 requests/minute per IP (Closes #173)
- **M3:** API token comparison in the auth middleware now uses `crypto.timingSafeEqual()` instead of `===`, preventing timing side-channel attacks (Closes #174)
- **M4:** `/api/restore` now validates each shot object before writing — requires `id` (positive integer) and `timestamp` (number, if present) (Closes #175)
- **M5:** Added `Permissions-Policy: camera=(), microphone=(), geolocation=()` response header (Closes #176)

## [1.87.0] – 2026-06-24

### Changed
- **Refactor:** `live-sync.js` split into `lib/preheat.js`, `lib/sync.js` and `lib/poll.js` — each module has a single responsibility, clean dependency direction (Closes #168)
- **Refactor:** `data.js` — generic `loadJson()` helper eliminates repeated try/catch/read/parse boilerplate for 7 simple load functions (Closes #169)
- **Fix:** Server startup no longer silently skips shot sync when machine power check fails — async IIFE with individual try/catch ensures `scheduleNextSync()` always starts (Closes #170)

## 1.86.0
- fix: roast date is no longer an editable field in the shot annotation tab — it is now always derived automatically from the coffee library (respecting the active bag at shot time); this fixes stale dates when using quickClone and ensures the value stays in sync when the coffee is changed; closes #167

## 1.85.0
- feat: in-app update check — GLP now polls `GET /api/version` on startup, compares the running version against the latest GitHub release (1 h cache), and shows a dismissible banner when an update is available; closes #166
- feat: one-click update via HA Supervisor — the banner's "Install now" button calls `POST /api/update` which triggers `POST http://supervisor/addons/self/update`; the add-on restarts automatically; not available when running outside HA

## 1.84.4
- fix: add `io.hass.version`, `io.hass.type` and `io.hass.arch` labels to all ghcr.io images — Supervisor 2026.06 changed update detection to use these labels; without them the store could not reliably detect available updates; closes #165

## 1.84.3
- fix: preheat no longer restarts after a Home Assistant restart — on app start `currentTemp` is null (not yet polled); `startLivePolling()` now trusts the file-restored `switchOnAt` when the machine has not been off long enough to cool; treats `switchOffAt === null` (never turned off) as "still warm"; closes #164

## 1.84.2
- fix: changing the coffee name in the annotation panel now always updates the roast date from the coffee library — previously the auto-fill was skipped if a roast date was already present (e.g. after \"Copy from last\"); closes #163

## 1.84.1
- fix: the „machine ready / warm-up complete“ HA notification was hardcoded English — it is now localized to the Home Assistant instance language (de/en/it/fr/es/nl, fallback German), so a German user no longer gets it in English; closes #162

## 1.84.0
- feat: shot score now closer to coffee best practice — added an **Extraction Yield** factor (SCA "Golden Cup" 18–22 %, active only when TDS + dose are annotated) and the **temperature** factor now combines stability with accuracy vs the shot's target temperature (fallback band 90–96 °C), so a stable but wrong-temperature shot (e.g. boiler-off) no longer scores full on temperature; closes #161

## 1.83.1
- fix: the Docker builder stage now copies `lib/` before `npm run build` — the frontend build imports the shared `lib/score.js`, so the v1.83.0 image build would otherwise fail.

## 1.83.0
- feat: the shot **score** (0–100) is now computed once in the backend (`lib/score.js`) and served on each shot via `/shots.json`, `/api/shots/last` and `/api/shots/:id`. The frontend and the HA integration now read this single value instead of each re-implementing the scoring — one source of truth. Scoring unchanged (weighted pressure, temperature stability, duration, brew ratio, channeling).

## 1.82.7
- fix: `/api/token` now accepts HA Supervisor token verification as a third auth path — integration sends `Authorization: Bearer {SUPERVISOR_TOKEN}`, add-on verifies against `http://supervisor/info`; this fixes 401 errors on `/shots.json` when Docker NAT exposes the HA core connection from a non-private source IP; closes #158

## 1.82.6
- fix #155 (corrected): restore same-profile filter for comparative grind advice; profile names are now `.trim()`-normalized before comparison to avoid whitespace mismatches; minimum comparable-shot threshold lowered from 2 → 1 so profiles with fewer annotated shots also show comparisons

## 1.82.5
- fix: grinder maintenance threshold mode no longer resets to shots after restart — saved `null` was overwritten by the default `200` on reload due to `??` instead of `in`-check; closes #154
- fix: "This week" KPI now counts shots in the current calendar week (Mon–Sun) instead of a rolling 7-day window; closes #156
- fix: comparative grind advice now shown for all annotated profiles, not just Adaptive — profile-name filter removed; coffee + grinder + dose match is sufficient; closes #155
- fix: customer statistics panel now uses a dedicated `/api/orders/stats` endpoint that reads all completed orders without the 100-entry queue cap, so stats are always accurate; closes #153
- fix: XSS — grinder name in maintenance card title now correctly HTML-escaped

## 1.82.4
- feat: publish pre-built Docker images to ghcr.io — GitHub Actions now builds and pushes amd64/armv7/aarch64 images on every release; HA pulls the pre-built image instead of building locally; eliminates build-cache issues and slow/broken update detection introduced in HA Supervisor 2026.06; closes #150

## 1.82.3
- feat: mini chart thumbnails in comparison shots panel — the expandable grind advice panel now shows shot curves (pressure blue, flow orange) as SVG thumbnails in a grid instead of plain text rows; each thumbnail is clickable and navigates to that shot; closes #149

## 1.82.2
- feat: expandable comparison shots in grind advice — the comparative grind advice bar now has a ▸ toggle; clicking it reveals all comparison shots as compact rows (date · grind setting · score · duration), sorted best-first; clicking a row navigates to that shot; closes #148

## 1.82.1
- feat: extend accent gradient to tabs, nav, sidebar, score badge — active mode-btn and lib-tab underlines are now gradient (::after pseudo-element); active sidebar shot gets a gradient left border (border-image); score-ok badge uses gradient text (background-clip: text); ss-ok pill uses --accent-glow; closes #147

## 1.82.0
- feat: accent color themes — 5 selectable color schemes in Settings: Amber (default), Ocean (blue→cyan), Aurora (indigo→purple), Ember (red→orange), Forest (green→teal); accents applied via CSS custom properties (`--accent`, `--accent-from`, `--accent-to`, `--accent-glow`); gradient on save buttons and glow on active pills/tabs; persisted in `localStorage` as `glp_accent_theme`; closes #146

## 1.81.0
- feat: score trend warning — if the last 5 scored shots show a declining trend (slope < −1.5 pts/shot via linear regression), a warning banner appears in the Analytics summary; closes #144
- feat: dial-in summary per bean — bean cards now show how many shots it took to first reach score ≥ 80 (🎯 Dial-in: X Shots); closes #144
- feat: barista push notification when machine is preheated — once the configured preheat time elapses, the barista device receives "☕ Machine ready"; one notification per machine-on cycle; requires `baristaNotifyService` in orders settings; closes #145

## 1.80.0
- feat: comparative grind recommendation — below the duration-based grind advice a second line appears when ≥2 comparable shots exist (same coffee + grinder + profile, dose ±1 g, annotated grind setting + score); shows which grind setting historically produced the best score and whether to go finer/coarser; grind setting is parsed as a number from free text ("23 Clicks" → 23); closes #143

## 1.79.0
- feat: milk stock deduction from shot annotation — new **Milchsorte** selector in the annotation panel (appears when a drink type is selected and milk types exist in the library); when milk type is set for the first time on a shot and the drink has `milkMl` configured, the milk stock is automatically reduced; new endpoints: `GET /api/library/milks`, `POST /api/library/milk/:id/deduct`; closes #142

## 1.78.1
- fix: milk form open/close now uses `classList.add/remove('open')` instead of `style.display` — form was always staying hidden because the CSS default `.lib-add-form { display: none }` overrode the inline style removal

## 1.78.0 (+ refactor)
- refactor: split `constants.js` translations into per-language files — `public-src/i18n/{de,en,it,fr,es,nl}.js`; `constants.js` reduced from 1474 to 99 lines; no behaviour change

## 1.78.0
- feat: milk tab in library — add milk types (name, emoji, stock in ml), track stock with progress bar and low/empty indicators, restock via inline input; each order menu item gets an optional "ml per order" field; orders view shows a live milk stock panel with demand from pending/accepted queue and remaining stock per milk type; new endpoints: `POST/PUT/DELETE /api/library/milk`, `GET /api/orders/milk-stock`; closes #140

## 1.77.1
- feat: delete individual bag from bean bag history — each bag row in the Packungsverlauf now has a ✕ button; deleting the active (most recent) bag automatically rolls back to the previous one; last remaining bag cannot be deleted; closes #141

## 1.77.0
- feat: bean-sourced variants — each menu item can be toggled (🫘) to pull variants from the active bean library instead of manually entered strings; active beans (stock_g > 0) are returned by new `GET /api/orders/active-beans`; pairs with glp-order-card v1.9.0; closes #139
- feat: ordered-by block in shot detail — when a shot is linked to an order, customer + drink + variant + note are now shown in a block above the chart (and in the annotation badge); the info is already stored since v1.76.1; closes #138 (display follow-up)

## 1.76.1
- fix: order context (drink, variant, note) now stored in shot annotation on order complete — `orderedBy` object in the annotation now includes `item`, `variant`, and `note` in addition to `customer`/`haUserId`/`orderId`; closes #138

## 1.76.0
- feat: menu item variants — each drink in the order menu can have optional variants (e.g. Regular / Decaf, Oat / Whole Milk); admin adds/removes variants per item via chip editor in the Orders menu admin; order stores `variant` field; barista view shows variant next to item name; push notification title includes variant; new `variants` field on menu items (`PUT /api/orders/menu/:id`), new `variant` field on orders (`POST /api/orders`); pairs with glp-order-card v1.8.0; closes #137

## 1.75.0
- feat: barista push notification on new order — configure a barista notify device in the Push Notifications section of the Orders tab; the barista receives a push notification (title: item name, body: customer + note) whenever a new order is placed; stored as `baristaNotifyService` in `/data/orders_settings.json`; closes #136

## 1.74.1
- perf: `writeFileSafe` now uses `JSON.stringify(data)` instead of `JSON.stringify(data, null, 2)` — removes whitespace/newlines from all persisted JSON files (~25% storage reduction); existing pretty-printed files are unaffected on read and minified on next write; closes #135

## 1.74.0
- feat: maintenance log — persistent history of all service events per machine; every "Mark as done" click creates a log entry (date, task, shot count, machine hostname); manual entries can be added via form (task selector, date picker, notes); entries can be deleted; stored in `/data/maintenance_log.json` (max 500 entries); new endpoints: `GET/POST /api/maintenance/log`, `DELETE /api/maintenance/log/:id`; closes #134

## 1.73.1
- fix: analytics crash — `t('analytics_days')` was called without args, the i18n helper immediately invokes function-values, returning `"undefined Tage"` instead of the function; then calling that string as a function threw a TypeError that crashed all of `initAnalytics()`; fixed to `t('analytics_days', n)` in both KPI and personal-bests sections

## 1.73.0
- feat: analytics — 5 new sections: Summary KPIs (total shots, avg score, total coffee, this week, longest streak), Personal Bests (best shot with link, longest streak, favourite bean/profile, busiest day), Grinder Stats (cards identical to bean stats), Dose & Ratio Distribution histograms, Time of Day bar chart (shots by hour, coloured by avg score); closes #132

## 1.72.4
- fix: auth middleware now bypasses `/api/token` so the endpoint can apply its own IP-based check — previously the middleware blocked all unauthenticated `/api/*` requests including `/api/token` itself, making it impossible for the integration coordinator to ever obtain a token; closes #133

## 1.72.3
- fix: `/api/token` now accepts requests from any private/loopback IP (10.x, 172.16–31.x, 192.168.x, 127.0.0.1) — HA Core may reach the add-on from a Docker bridge IP (172.17.x.x) or host-routed IP that is not in the Supervisor subnet (172.30.x.x); closes #133. The Ingress-Path bypass in the auth middleware remains strictly 172.30.x.x.

## 1.72.2
- docs: DOCS.md + DOCS.de.md comprehensive update — NL language added to language table, API token section updated (v1.72.0 /api/token change + direct-URL glp_token), Library tab updated (recipes, bag tracking, decaf), tab names corrected (Einwählen→Dial-in, Bestellungen→Orders in EN), preheat section updated (thermal stability detection), Orders tab updated (queue ETA), UI language section added (DE/EN/IT/FR/ES/NL)

## 1.72.1
- fix: Vite reverted to 6.x — Vite 8 uses Rolldown (Rust native binaries) which has no musl/Alpine build, causing the Docker image build to fail on all HA-supported architectures; Vite 6 (pure JS bundler) works correctly on Alpine
- fix: Dockerfile updated from `node:18-alpine` (EOL April 2025) to `node:20-alpine` (LTS)

## 1.72.0
- security: **apiToken no longer returned by unauthenticated `/api/status`** — new `/api/token` endpoint returns the token only to requests from the HA Supervisor network (172.30.x.x) or already-authenticated callers; closes #131 (Finding 1)
- security: **ingress header bypass restricted to Supervisor source IP** — `X-Ingress-Path` is now only trusted when the request originates from `172.30.x.x`; external LAN clients can no longer spoof the header to bypass authentication; closes #131 (Finding 2)

## 1.71.1
- fix: firmware version detection — `fetchMachineVersion()` tried only `/api/system/info` (doesn't exist on Gaggiuino); now also tries `/api/firmware` and `/api/about`; additionally extracts firmware from `/api/system/status` response fields every live-poll cycle; as last fallback reads `softwareVersion`/`buildNumber`/`buildDate` directly from the shot JSON at sync time

## 1.71.0
- feat: Nederlands (NL) added as sixth UI language — complete translation of all keys incl. Library, Recipes, Orders, Maintenance, Charts

## 1.70.1
- fix: i18n — chart labels, tooltip titles and y-axis descriptions were hardcoded in German; now use `t()` with keys `chart_pressure`, `chart_flow`, `chart_weightflow`, `chart_weight`, `chart_temp`, `chart_target_*`, `chart_time`, `chart_*_unit`; `'gerade eben'` in orders view replaced with `t('orders_just_now')`; all 5 languages covered

## 1.70.0
- feat: orders — **queue ETA** (#130): new endpoint `GET /api/orders/queue-eta` calculates estimated wait time per order (sum of remaining accepted-order time + position × avg preparation time from last 10 orders); barista view shows queue banner when ≥2 orders are active and pre-fills ETA picker; customer card (glp-order-card v1.7.0) shows queue position and wait time when order is pending

## 1.69.0
- feat: shots — **bean age at shot time** (#129): `beanAgeDays` is now calculated automatically on annotation (shot timestamp − roast date of the active bag) and stored in the annotation; freshness badge now shows "X days at shot time" instead of current age; selecting a bean shows a hint with the calculated age; roast date auto-fill uses the bag that was active at shot time

## 1.68.0
- feat: preheat thermal stability detection improved (#124): `isTempStable()` now uses **range (max−min ≤ 1.5 °C)** over the last 30 seconds instead of statistical variance over the full history — reacts to recent stability even if the machine oscillated earlier; `state.stabilityReady` flag tracks whether preheat was completed by stability or timer; `/api/preheat` response includes `stabilityReady: bool`

## 1.67.1
- feat: library recipes — **water amount (g)**, **ice amount (g)** and **source URL** as new fields; recipe card shows 💧/🧊 in the parameter row and a clickable 🔗 link

## 1.67.0
- feat: library recipes — **brew method** (Espresso / AeroPress / V60 / French Press / Moka / Cold Brew), **water temperature**, **grind size** and **workflow steps** (ordered list with optional duration per step); recipe card shows all steps numbered; steps can be added/removed live in the form

## 1.66.0
- feat: library — **decaf flag** (#127): beans can be marked as decaffeinated (checkbox in the form, green DECAF badge on the card)
- feat: library — **bag tracking** (#128): "New Bag" button per bean; current bag + total consumption across all bags; collapsible bag history
- feat: library — **recipes** (#126): new "Recipes" tab with name, drink type, dose/yield/time, profile, bean, notes; full CRUD

## 1.65.2
- docs: DOCS.md + DOCS.de.md updated — orders push-notification section now documents both broadcast recipients (open/close with preheat-awareness) and per-customer mapping

## 1.65.1
- feat: orders — broadcast notification when orders are **disabled**: "🚫 Kaffeebar geschlossen — Die Bestellannahme wurde beendet."

## 1.65.0
- feat: orders notify-mapping shows all HA `person.*` entities (not just past customers) — barista can assign devices before the first order; merged with order-history customers; closes #125 (partial)
- fix: orders open-notification text includes "Bestellungen über das Menü Kaffeebar aufgeben"

## 1.64.0
- feat: orders — broadcast-recipients config in barista UI; barista selects which HA devices get notified when orders open; preheat-aware message: "opens in ~X min" while warming up, "open now" when ready; `broadcastRecipients` array stored in orders settings; closes #125

## 1.63.0
- feat: orders — customer-chosen notify service: `notifyService` field stored on order (validated to `notify.*`); accept/complete/decline prefer `order.notifyService` over per-user barista mapping; glp-order-card v1.6.0 sends the selection; closes #12 (glp-order-card)

## 1.62.7
- fix: hamburger icon (☰) still clipped on left edge on mobile — `#mobileMenuBtn` had `padding: 0 12px 0 0` (no left padding) and `#mode-bar` has `padding: 0` on mobile; added 12 px left padding; closes #123

## 1.62.6
- fix: hamburger menu icon (☰) was clipped on mobile — `#mode-bar` had `overflow: hidden` which cut off the icon; removed (scroll is handled by `#mode-bar-scroll`); closes #122
- fix: chart tooltip and corsair crosshair remained visible after lifting finger on mobile — added `touchend` listener to shot chart, P·Q chart and fullscreen chart that clears active elements and resets the crosshair; closes #122
- fix: sidebar action buttons (compare ⇄, delete 🗑) and collapse button had too little space from the right sidebar edge on mobile — increased `padding-right` on shot rows (12→18 px) and adjusted sidebar header padding in mobile breakpoint; closes #122

## 1.62.5
- fix: CSP header from v1.62.4 blocked all `onclick` event handlers — entire UI was non-interactive; added `'unsafe-inline'` to `script-src` (required: HTML contains ~57 inline handlers) and added `fonts.bunny.net` to `style-src` + `font-src` for Figtree font

## 1.62.4
- fix: `initProfilesCache` IIFE ran before `const state` / `const log` were declared (TDZ bug) — profile cache from v1.62.1 never actually loaded on startup; fix: moved `require` calls above the IIFE; closes #119
- fix: sync no longer crashes when machine `/latest` returns no `lastShotId` — added null-guard with early-return
- fix: `/api/restore` now rejects payloads with more than `MAX_SHOT_ID` shots to prevent DoS via oversized arrays
- fix: removed redundant `require('fs')` inside `/api/status` handler (was shadowing top-level import)
- fix: removed unused `getHaState` import in `routes/system.js`
- feat: `Content-Security-Policy` header added — allows `'self'` + `cdn.jsdelivr.net` (Chart.js + QRCode)

## 1.62.3
- fix: fullscreen chart now shows the vertical crosshair cursor line — `corsairPlugin` was registered on the main chart but missing from the fullscreen chart config; closes #118

## 1.62.2
- fix: drink type (Getränk) now actually saved — `drinkType` was missing from the annotation write in `POST /api/shots/:id/annotate`; closes #117
- fix: quickClone (← Letzten) now correctly restores drink type pill selection

## 1.62.1
- fix: profile list now persisted to `/data/profiles_cache.json`; loaded from cache on startup so `select.gaggiuino_profiler_profile` is immediately available even when the machine is off; live fetch updates cache, failed fetch falls back to cache; closes #116

## 1.62.0
- feat: profile proxy endpoints (`GET /api/machine/profiles`, `POST /api/machine/profile/set`) now call the Gaggiuino machine directly — no longer depend on ALERTua/hass-gaggiuino or `select.gaggiuino_profile`; profile list cached in `state.machineProfiles`; closes #115
- feat: new `GET /api/machine/status` endpoint — returns cached machine status (temp, pressure, waterLevel, weight, upTime, profileId/Name, brewSwitchState, steamSwitchState) from the 1 s live poll; `available: false` when machine has not been polled yet
- chore: `backgroundHaCheck()` no longer polls `sensor.gaggiuino_latest_shot_id` from HA — auto-sync continues to work via scheduled sync + `syncAfterBrew()`; removes a residual ALERTua dependency

## 1.61.1
- chore: remove PWA — delete Service Worker (sw.js) and Web App Manifest (manifest.json); remove manifest link from HTML; remove SW registration from JS; remove PWA section from docs and README; closes #114

## 1.61.0
- feat: light/dark theme toggle — CSS refactored to use 11 custom properties (--gray-200…950, --accent, --ok, --err); 303 hardcoded colour values replaced with var(); [data-theme="light"] override inverts the scale; theme stored in localStorage (glp_theme); toggle added as first card in Settings; closes #113
- feat: drink type annotation now uses pill/chip buttons instead of a native <select>; pills render from the menu, active pill highlighted in amber, click again to deselect; closes #112
- feat: new glp-ha-theme.yaml in repo root — installable HA themes "GLP Dark" and "GLP Light" covering sidebar, header, cards, inputs, switches, status colours; closes #113
- fix: P-Q chart no longer shows misleading filled triangle — switched from type:line/fill:true to type:scatter with showLine:true and fill:false; small point dots (r=1.5) give density indication; x-axis now auto-scales to actual max flow + 10 % headroom instead of fixed max:5; applied to both normal and fullscreen view; closes #111

## 1.60.0
- feat: shots — new "Drink" field in the annotation panel; populated from the same menu used by the orders feature (GET /api/menu, always accessible regardless of enable_orders); drink emoji + name shown as a subtle badge in the sidebar; closes #110

## 1.59.0
- feat: shots — annotation fields (all text inputs, numbers, roast date, textarea, star rating) auto-save 1 s after the last keystroke; a green "✓" indicator appears briefly next to the Save button; manual Save still works; closes #98
- feat: shots — primary shot selection and compare shot selection are persisted in `localStorage`; page reload restores the last viewed shot and active comparison; closes #100

## 1.58.0
- feat: orders — notify all mapped customers via HA push when shop opens (orders enabled → true); no-op when SUPERVISOR_TOKEN absent or mapping empty; closes #108
- feat: orders — menu items get `createdAt` timestamp on creation (for "New" badge in order card); closes #109
- feat: orders — menu items get `trending` boolean (default false); PUT `/api/orders/menu/:id` accepts `trending`; barista can toggle trending via 🔥 button in menu admin; closes #107
- feat: orders — browser notification + chime when new pending orders arrive on barista side; permission requested on first visit to orders view; closes #99
- feat: shots — `orderedBy` badge shown in annotation panel when a shot was linked to an order (customer name in amber badge); closes #106

## 1.57.1
- fix: clicking a shot in the left sidebar from any non-shots view now switches to shots mode — previously `updateView()` ran but the shots view stayed hidden (`display:none`); also fixes `goToShot()` scroll timing (requestAnimationFrame → setTimeout 50 ms so layout is computed after display change); closes #104

## 1.57.0
- feat: sync retry with exponential backoff — on machine connection failure the scheduler retries 3 times before returning to the regular interval (30 s → 60 s → 120 s); `syncShots()` now returns a boolean; `state.syncRetryCount` and `GET /api/status` expose the current retry attempt; closes #102

## 1.56.0
- feat: global `goToShot(id)` — clicking any shot reference from any view instantly switches to Shots mode, selects the shot, and scrolls the sidebar to it; closes #104
  - Analytics calendar: day cells are now clickable — navigates to the most recent shot of that day
  - Analytics trend chart: clicking a data point navigates to that shot; tooltip shows "↗ Shot anzeigen"
  - Orders history: completed orders with a linked shot show a "Shot #N" badge that navigates on click
  - Dial-in cards: simplified to use `goToShot()` (was `selectShot + switchMode`)

## 1.55.0
- fix: Dockerfile runtime stage now copies `lib/` and `routes/` directories — v1.54.0 crashed on startup with `Cannot find module './lib/constants'` because the multi-stage build only copied `server.js`; closes #103
- feat: OpenAPI 3.0.3 spec — all 42 API endpoints documented with request/response schemas; served as JSON at `GET /api/openapi.json` (no auth required); spec committed as `openapi.yaml`; closes #101

## 1.54.0
- refactor: split monolithic `server.js` (~1340 lines) into `lib/` modules (`constants`, `helpers`, `state`, `data`, `ha`, `live-sync`) and `routes/` modules (`shots`, `library`, `maintenance`, `orders`, `system`, `backup`, `import`); `server.js` reduced to ~85-line entry point; closes #97
- security: `writeFileSafe()` — all JSON writes now use atomic rename-swap (write to `.tmp`, then `fs.renameSync`) to prevent half-written files on crash; closes #97
- security: `withFileLock()` async mutex per file — prevents interleaved load→modify→save races under concurrent requests; closes #97
- security: `haUserId` in order placement now prefers the `X-GLP-HA-User-ID` header (set by glp-integration from the authenticated HA session) over the client-supplied body field — prevents user impersonation; closes #97
- fix: `/api/restore` body limit raised to 50 MB before the global 16 kB limit is applied — previously large restores were silently rejected; closes #97

## 1.53.0
- feat: HA push notifications for orders — barista configures a per-customer `haUserId → notify.<device>` mapping in the backend UI (Orders → Push-Benachrichtigungen); the add-on calls the configured `notify.*` service via Supervisor API on accept, complete, and decline; mapping stored in `/data/notify_mapping.json`; new endpoints: `GET /api/orders/notify-services`, `GET /api/orders/notify-mapping`, `POST /api/orders/notify-mapping`; no-op when `SUPERVISOR_TOKEN` is absent; closes #96

## 1.52.0
- fix: ETA preset buttons ("2 min" etc.) now sync their value into the custom input field — previously `acceptOrder()` always read the input's stale default (5); also: typing in the custom input now deselects all preset buttons; closes #94
- feat: orders history management — per-entry delete button (trash icon) on each done/declined order card; "Verlauf löschen" button clears all history at once; backend: `DELETE /api/orders/:id` and `DELETE /api/orders/history`; closes #94

## 1.51.4
- fix: sidebar delete icon barely visible — color raised from `#3f3f46` to `#71717a`

## 1.51.3
- fix: sidebar delete button — replace `🗑` emoji (uncontrolled size, clipped by overflow:hidden) with MDI trash SVG; 28×28 px hit target, red hover tint matching library buttons; closes #93
- fix: sidebar collapse/expand buttons — replace `‹`/`›` characters with MDI chevron SVGs; `margin-left: auto` pushes the button to the far right of the header so it no longer sits cramped against the flap-board digits

## 1.51.2
- fix: library edit/delete buttons now use Material Design SVG icons (pencil + trash-can-outline) instead of text labels — no more clipping on mobile, consistent with MDI design language; permanent-delete button in trash view also replaced (`✕` → trash icon); icon buttons have a 28×28 px minimum hit target; closes #92

## 1.51.1
- fix: Library view mobile layout — form grid breakpoint raised to 640px so fields stack on actual phones; lone last field spans full width; bean card actions move to a separate row below the info text on narrow screens; action buttons use flat ghost style (no border box); closes #91

## 1.51.0
- feat: `/api/preheat` now includes `targetTemp` (current target temperature in °C from the machine); `currentTargetTemp` is persisted across polling cycles so the value survives temporary zero readings; closes #85

## 1.50.1
- Fix: Vite default `base: '/'` generated absolute asset paths (`/assets/…`) that break under HA ingress; set `base: './'` so paths are relative and work at any ingress sub-path

## 1.50.0
- Refactor: split `public/index.html` monolith (~5500 lines) into Vite + vanilla JS modules under `public-src/`; 19 ESM modules across `views/`, `components/`, and shared helpers; mutable state consolidated in `state.js`; Vite bundles CSS + JS into `public/assets/` at build time; closes #87

## 1.49.3
- Fix: `setOrdersEnabled()` silently swallowed save errors and showed optimistic "aktiv" toggle state even when the server write failed; on error the UI now re-fetches the actual server state and reverts the toggle accordingly; closes #86

## 1.49.2
- Security: validate `x-ingress-path` header value against expected slug path instead of mere presence check — prevents auth bypass via header spoofing
- Security: add `X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy` response headers
- Security: in-memory rate limiting on write endpoints — library mutations (30/min), order placement (10/min), restore (3/min)
- Security: maintenance threshold values validated to sane ranges (shots: 1–10000, days: 1–365); closes #84

## 1.49.1
- Docs: update architecture diagram and component descriptions to reflect all four GLP components (add-on, integration, Shot Card, Order Card); add GLP Order Card section; update "three components" references

## 1.49.0
- Feature: order system is now opt-in — new config option `enable_orders` (default `false`); Bestellungen tab is hidden when disabled; all `/api/orders/*` endpoints return 404 when disabled; `GET /api/status` exposes `ordersFeature` flag; closes #83

## 1.48.0
- Feature: shot tagging — `POST /api/orders/:id/complete` merges `orderedBy: { customer, haUserId, orderId }` into the shot annotation (non-destructive, existing annotation fields preserved); closes #81
- Feature: customer statistics section in Bestellungen tab — collapsible panel showing global totals (total completed orders, most popular drink) and per-customer cards (total, favourite drink, last order date); computed client-side from existing order history; closes #82

## 1.47.0
- Feature: shot summary for order card — `POST /api/orders/:id/complete` now stores `shotId` (ID of the last non-trashed shot at completion time); new public endpoints `GET /api/shots/last` and `GET /api/shots/:id` for customer card shot retrieval; closes #80

## 1.46.0
- Feature: order acceptance toggle — barista can pause/resume order acceptance from a toggle switch at the top of the Bestellungen tab; when paused, `POST /api/orders` returns 503; customer card shows "Bestellungen momentan pausiert"; state persisted in `/data/orders_settings.json`; closes #79

**New server endpoints:**
- `GET /api/orders/settings` — public; returns `{ enabled: bool }`
- `POST /api/orders/settings` — auth; sets `{ enabled: bool }`

## 1.45.0
- Feature: order management system — new "Bestellungen" tab in the GLP web UI for barista order management; order flow: pending → accepted (with ETA picker: 2/5/10/15/20 min or custom) → done; barista can also decline with a free-text reason; order queue auto-refreshes every 10 s; order tab badge shows number of pending orders; machine-off banner when switch entity is configured and off; menu management (add/delete drinks with emoji) stored in `/data/menu.json`; default menu: Espresso, Ristretto, Lungo, Cappuccino, Latte Macchiato, Flat White; customer orders via new REST endpoints (see below); completed orders auto-pruned after 7 days; all 5 languages translated (DE/EN/IT/FR/ES); closes #77

**New server endpoints:**
- `GET /api/orders/menu` — public, returns menu items
- `POST/PUT/DELETE /api/orders/menu/:id` — menu CRUD (auth required)
- `GET /api/orders` — all orders barista view (auth required)
- `GET /api/orders/mine?haUserId=` — customer's own orders (auth required)
- `POST /api/orders` — place order (auth required)
- `POST /api/orders/:id/accept` — accept with ETA (auth required)
- `POST /api/orders/:id/complete` — mark done (auth required)
- `POST /api/orders/:id/decline` — decline with reason (auth required)

## 1.44.0
- Feature: expose `/api/machine/profiles` (GET) and `/api/machine/profile/set` (POST) endpoints — proxy to HA `select.gaggiuino_profile` entity via Supervisor API; used by the GLP Lovelace card; gracefully returns `{ available: false }` when the Gaggiuino HA integration is not installed; closes #76

## 1.43.1
- Fix: add-on failed to start on Node.js 18 — cheerio pulls in undici which references the `File` global added only in Node.js 20; added polyfill using `buffer.File` (available since Node.js 18.13.0) at the top of server.js; closes #75

## 1.43.0
- Feature: import coffee from kaffeebraun.com URL — paste any product URL from kaffeebraun.com into the new 🔗 URL field in the Library tab; the server fetches and parses the page (cheerio) and pre-fills name, roaster, origin, aromas, roast level and processing method; imported beans show "Imported from kaffeebraun.com · date" in the bean card; closes #74

## 1.42.2
- Fix: barcode scan showed no feedback when product not found — status message was set on the already-hidden modal; modal now stays open for 1.8 s to show the result before auto-closing and opening the form; same fix for network errors; closes #73

## 1.42.1
- Fix: Dial-In cards showed '–' for pressure — `getShotData()` returns `{x,y}` objects from `mapToXY()` but the pressure filter treated them as raw numbers; fixed to read `pt.y` correctly; closes #72

## 1.42.0
- Feature: PWA support — GLP can now be installed as a standalone app via "Add to Home Screen" on Android and iOS; app shell (index.html, fonts, Chart.js, qrcode.js) is cached by a service worker for instant load; API calls and shot data always go to the network; closes #27

## 1.41.0
- Feature: barcode and QR scanner in coffee library — tap the Scan button next to "Add Bean" to scan any EAN/UPC barcode or QR code; EAN/UPC codes are looked up via the Open Food Facts API (no key required); the GLP QR schema (`glp://coffee?name=...`) enables instant full import; each bean card now has a QR button that generates a shareable QR code; closes #70

## 1.40.0
- Feature: grinder cleaning schedule in Maintenance tab — each grinder from the library gets its own maintenance card with a configurable shot or day threshold; marking done and adjusting thresholds work identically to built-in machine tasks; deleting a grinder from the library also removes its maintenance entry; closes #65

## 1.39.0
- Fix: maintenance threshold UI now shows a Shots/Days toggle — only one mode is active at a time; switching mode saves immediately and resets the value to a sensible default (shots: 200, days: 30); tasks that previously had both thresholds set default to shots mode; closes #69

## 1.38.0
- Fix: removed redundant `port` option from add-on options — the port is always fixed at 8099 internally; users who need a different external port use the HA Netzwerk port-mapping panel; closes #66
- Fix: `machine_url` option renamed to `machine_host` — enter only the hostname or IP (e.g. `gaggia.intern` or `192.168.1.100:8080`); the `/api/shots` path is appended automatically; full URLs (with `http://`) continue to work for backwards compatibility; closes #67

## 1.37.0
- Fix: all user-visible error and status strings now go through the `t()` translation system — delete errors, load errors, restore errors and live-status labels (`ready`/`brewing`/`error`) are now shown in the selected UI language (DE/EN/IT/FR/ES); closes #68

## 1.36.0
- Fix: active tab not scrolled into view on mobile — switching tabs no longer leaves the tab bar scrolled to a position where earlier tabs (e.g. "Shots") are partially hidden; `switchMode()` now calls `scrollIntoView` on the active button after each switch; closes #64
- Fix: library bean/grinder edit form stayed 2-column on narrow screens — `.lib-form-grid` now collapses to single column at ≤ 480 px
- Fix: added `-webkit-overflow-scrolling: touch` to `#mode-bar-scroll` for smooth momentum scroll on iOS
- Fix: tab padding reduced to `12px 10px` and font to `.75rem` at ≤ 480 px so more tabs fit without scrolling; all content views use `12px` padding on narrow screens

## 1.35.0
- Feature: preheat timer survives add-on restarts — `switchOnAt`/`switchOffAt` persisted in `/data/preheat_state.json`; state is restored on startup if younger than 24 h; if temperature is already stable at target (rolling variance of last 60 readings < 1.5 °C²) the preheat is auto-completed immediately; closes #63
- Fix: shot calendar (`Shot-Kalender`) was clipped on the right side — container width was sampled once at render time via `offsetWidth`; switched to `getBoundingClientRect().width` and added a `ResizeObserver` so the calendar redraws when the container resizes (e.g. sidebar toggle)
- Chore: removed all emoji characters from server.js log output and translated remaining German log strings to English

## 1.34.1
- Security: API token is now auto-generated at first start (64-char cryptographically random hex via `crypto.randomBytes(32)`) and persisted in `/data/api_token.txt` — no user configuration required; token is distributed transparently via `/api/status` (public endpoint); browser UI and HA integration fetch and use it automatically; closes #60

## 1.34.0
- Security: optional API token for direct port 8099 access — set `api_token` in add-on options; if set, all `/api/*` and `/shots.json` requests must include the `X-GLP-Token` header (HA Ingress requests bypass this check as they are already authenticated by HA); browser UI reads token from localStorage and shows a token-entry modal on 401; closes #59

## 1.33.1
- Fix: firmware version not displayed in GLP header — `fetchMachineVersion()` was called only once at startup; if the machine was off or slow to respond, the version was never retried; now retried every 30 s until successfully fetched; closes #58

## 1.33.0
- Feature: export Gaggiuino-compatible profile JSON from any shot — if the shot contains the original profile (phases array), it is exported directly with annotation data merged into the recipe; if not, a profile is generated from the shot's target pressure/flow datapoints with auto-detected preinfusion and extraction phases; button "↓ Profil" added to the shot toolbar; closes #36

## 1.32.6
- Fix: sidebar hint text was hardcoded German ("Klicke auf den Namen für Shot A …") — wired to new `sidebar_hint` translation key via `data-i18n-html`; added `data-i18n-html` support in `applyTranslations()` for HTML-containing strings; added `sidebar_collapse` / `sidebar_expand` tooltip keys for collapse/expand buttons; closes #57

## 1.32.5
- Fix: live chart x-axis was 10× too stretched — `timeInShot` was pushed as `elapsed × 10` but `elapsed` is already in 100ms units (the correct Gaggiuino format); removed the extra ×10
- Fix: live meta line showed "Shot undefined" — `shotId` doesn't exist during a live brew; replaced with profile name only

## 1.32.4
- Fix: live polling never started when machine was already on at add-on startup — `machineOn` defaulted to `true`, so `checkAndApplyMachinePower()` saw no state change and returned early without calling `startLivePolling()`; changed default to `false` so the first check always triggers the transition and starts polling

## 1.32.3
- Fix: `/api/system/status` returns an array — brew detection was always false because `statusRes.data.brewSwitchState` is `undefined` on an array; fixed with `Array.isArray(raw) ? raw[0] : raw`; also removed dead fallback field names (`brewActive`, `isBrewing`) — firmware only uses `brewSwitchState`; closes #38

## 1.32.2
- Fix: live chart was destroyed immediately on tab open — `initLiveChart()` was called before `connectLiveStream()`, which calls `disconnectLiveStream()` internally and sets `liveChart = null`; moved `initLiveChart()` inside `connectLiveStream()` so the chart is always created after cleanup; closes #38

## 1.32.1
- Security: prototype pollution fixed — maintenance task routes now validate against an explicit allowlist instead of bare property lookup (`VALID_MAINTENANCE_TASKS`)
- Security: `lastSyncError` no longer exposes raw internal URLs in `/api/status` — URLs are stripped before storing the error message
- Security: restore endpoint now requires `coffee_library` to be an object before writing to disk

## 1.32.0
- Feature: live reference shot is now auto-selected — when a brew starts the most recent shot with the same profile name is automatically applied as the dashed overlay; user can still override via the dropdown or clear it; closes #51

## 1.31.1
- Fix: preheat status label now shows configured warmup duration (e.g. "Aufheizen … · 20 min") alongside the countdown

## 1.31.0
- Feature: preheat / ready-to-brew timer — after the machine switches on, the Live tab shows a progress bar and countdown until the configured warmup time elapses; configurable via `preheat_time` option (default 20 min); timer does not reset on brief off/on cycles if the machine is still warm (temp > 80 °C and off for < 5 min); exposed via `/api/preheat` and as HA sensors (`preheat_ready`, `preheat_elapsed`, `preheat_remaining`) through the companion integration; closes #50

## 1.30.5
- Fix: maintenance `ok` status label was hardcoded as `'✓ OK'` and bypassed the translation system — now uses `t('maint_ok')` with proper translations in all 5 languages (DE/EN/IT/FR/ES)

## 1.30.4
- Fix: Maintenance tab cards now use a responsive 2-column grid on wider screens (≥ ~870 px) instead of a fixed 520 px single column; closes #49

## 1.30.3
- Fix: empty space to the left of the first tab removed — sidebar expand button now uses `display:none` instead of `opacity:0` so it takes no space when invisible; mode-bar padding reduced from 36px to 4px

## 1.30.2
- Fix: Live tab no longer shows as empty space before first status poll — button starts hidden in HTML and is only revealed once the switch state is known; fallback to visible if switch API is unreachable; closes #48

## 1.30.1
- Fix: Live tab is now always the leftmost tab and hidden entirely when the switch entity reports the machine as off (previously shown disabled); auto-redirects to Shots when machine turns off mid-session; no switch configured → tab always visible; closes #48

## 1.30.0
- Feature: reference curve in live mode — select any previous shot as a dashed overlay on the live chart; pressure, flow, weight and temperature shown semi-transparent in matching colors; selector persists across live mode re-entries; closes #24

## 1.29.1
- Fix: added `ports: 8099/tcp: 8099` to config.yaml — port is now exposed on the host network so the companion HA integration can connect; closes #47

## 1.29.0
- Feature: Maintenance tab — new "Wartung" tab with 5 maintenance cards: Entkalken, Backflush, Gruppenköpf Service, Dichtungen & Siebe, Wasserfilter; each card shows days/shots since last done, a color-coded progress bar, configurable thresholds, and a "Jetzt erledigt" button; red dot badge on the tab when any task is overdue; data persisted in `/data/maintenance.json`; all strings translated DE/EN/IT/FR/ES; closes #46

## 1.28.2
- Fix: mode bar no longer cuts off on mobile — nav tabs scroll horizontally (hidden scrollbar); ⚙ settings button is always visible, pinned right with a separator; closes #45
- Fix: settings view now scrollable on mobile — `min-height: 0` on `#settings-view` and `#main` allows flex children to scroll correctly; closes #45

## 1.28.1
- Polish: flap counter moved inline into the sidebar header — right-aligned next to the ‹ collapse button; smaller cells (20×30px) that fit without adding a separate block

## 1.28.0
- Feature: split-flap shot counter — Fallblattanzeige-style display at the top of the sidebar shows total shot count; digits flip individually with a staggered animation on load and whenever the count changes; closes #44

## 1.27.0
- Feature: configurable server port — new `port` option (default 8099, range 1024–65535) lets you change the listen port if 8099 is already in use; closes #42

## 1.26.1
- Polish: `nav_analytics` tab label now translated in all 5 languages (DE: Statistiken, IT: Statistiche, FR: Statistiques, ES: Estadísticas); closes #41
- Polish: sidebar expand button (›) is now transparent/borderless — matches the flat mode-bar style instead of showing a dark box; closes #41
- Polish: removed duplicate "☕ Bibliothek" button from annotation panel — Library tab in mode bar already provides this; closes #43

## 1.26.0
- Feature: Quick-Clone — "↩ Letzten" button in annotation panel copies bean, grinder, grind setting, dose and roast date from the previous shot; closes #21
- Feature: Keyboard shortcuts — ← / → arrow keys navigate between shots when no input is focused; closes #23
- Feature: Firmware version per shot — new shots are tagged with the controller firmware version at sync time and shown in the shot header; closes #35
- Feature: Bohnen-Inventar — optional "Vorrat (g)" field per bean in the library; shows consumed grams (from dose annotations), remaining stock, and a reorder badge when < 100 g left; closes #29

## 1.25.3
- Polish: "Einwählen" tab renamed to "Bezugslog" (DE) — better German

## 1.25.2
- Fix: live polling and sync pause when smart plug is off — `checkAndApplyMachinePower()` checks switch state on startup and every 30 s; polling resumes automatically when machine turns on; closes #39
- Polish: sidebar footer merged into one row — sync status, version badge, and sync button on a single line; version badge color lightened to be readable; closes #40

## 1.25.1
- Polish: Settings tab (⚙) in mode bar replaces sidebar footer controls — language switcher and Backup & Restore moved into a dedicated settings view with card layout; footer simplified to version badge only

## 1.25.0
- Feature: Backup & Restore — download all data (shots, annotations, coffee library, blocklist, trash) as a JSON file; restore via file upload; closes #26
- Feature: Degassing Tracker — roast date input in annotation panel now shows a colored progress bar with days since roast and a status label (too fresh / almost / optimal / aging / old); closes #28
- Feature: Dial-In Mode — new "Einwählen" tab shows the last N shots as metric cards (pressure, duration, dose, ratio, EY %) for quick grind adjustment; closes #22
- i18n: all new strings translated in DE / EN / IT / FR / ES

## 1.24.2
- Polish: sidebar footer split into two rows — sync status top, version + language bottom; cleaner layout
- Docs: README documentation links now point to GitHub Wiki (EN + DE)

## 1.24.1
- Fix: shot calendar no longer hides recent shots — minimum cell size lowered from 7px to 4px so all 52 weeks always fit within the container without cutting off the right side
- Docs: DOCS.md and DOCS.de.md replaced with short stubs; full documentation moved to GitHub Wiki

## 1.24.0
- Feature: Live mode shot timer ticks smoothly every 100ms (client-side wall clock, re-synced with machine data each poll) — no more 1-second jumps in the time display; closes #25
- Feature: Language switcher is now a compact dropdown instead of 5 inline buttons — saves space in the sidebar footer, same localStorage persistence

## 1.23.2
- Fix: shot calendar no longer requires horizontal scrolling — cell size is calculated dynamically from the available container width (min 7px), fits all 52 weeks on any screen size

## 1.23.1
- Fix: analytics layout no longer overflows horizontally — added `min-width: 0` to `#main`, `#analytics-view`, and `.analytics-card`; grid columns use `minmax(0, 1fr)` instead of `1fr`

## 1.23.0
- Feature: Multi-language UI — DE / EN / IT / FR / ES selectable via language switcher in sidebar footer
- Language auto-detected from browser (`navigator.language`), persisted in `localStorage`
- All UI strings translated; dynamic strings (grind advice, confirm dialogs, freshness badge) use `t()` helper
- Date formatting follows selected locale (`Intl` / `toLocaleString`)
- Fix: Analytics container no longer has a fixed max-width — uses full screen width on desktop and scales correctly on mobile

## 1.22.0
- Feature: Coffee Library is now a dedicated top-level tab ("Bibliothek") in the mode-bar — no longer a modal overlay
- The "☕ Bibliothek" button in the annotation panel switches to the new tab

## 1.21.1
- Fix: roastDate and tds now correctly persisted in annotation endpoint (were silently dropped, causing data loss after page reload)
- Fix: removed undefined broadcastLive() call in syncAfterBrew() — silent ReferenceError swallowed by catch block
- Fix: removed dead liveClients Set (leftover from SSE removal in v1.19.3)
- Hardening: server-side field length limits added to all library endpoints (name 200, roastDate 10, notes 1000)

## 1.21.0
- Feature: Analytics tab — new dedicated view with 4 sections
- Analytics: Score-Trend chart with 5-shot moving average (filter: last 30 / 90 / all shots)
- Analytics: Shot calendar — GitHub-style heatmap showing shot activity over the last 52 weeks
- Analytics: Bohnen-Auswertung — stats per bean (shot count, avg score, best score, avg duration)
- Analytics: Profil-Performance — horizontal bar chart with avg score per profile

## 1.20.1
- Fix: expand button (›) and mode tabs stay visible when scrolling with sidebar collapsed — mode-bar uses `position: sticky`

## 1.20.0
- Feature: Coffee Library — save beans (name, roaster, roast date, notes) and grinders in a persistent library (`/data/coffee_library.json`)
- Annotation panel: coffee and grinder fields now have browser autocomplete from library entries
- Annotation panel: roast date auto-fills when a library bean is selected and the field is empty
- Annotation panel: "☕ Bibliothek" button opens library management modal (add, edit, delete)
- Sidebar footer: current GLP version shown as subtle badge next to sync button

## 1.19.4
- Fix: server crash on start — removed leftover `broadcastLive()` call after SSE removal

## 1.19.3
- Fix: live mode replaced SSE/EventSource with fetch-polling — HA's ServiceWorker was blocking EventSource connections through ingress (#7)
- Server polls machine every second continuously (not only when client is connected)
- Frontend polls `api/live/data` every second; auto-reloads shot list when brew ends

## 1.19.2
- Fix: live mode brew detection now accepts `brewSwitchState`, `brewActive`, or `isBrewing` fields — handles multiple Gaggiuino firmware versions (#7)
- Debug: `GET api/debug/machine` shows raw `/api/system/status` response from controller
- Polish: sidebar collapse transition uses `cubic-bezier` + `will-change` for smooth GPU animation
- Polish: sidebar children get `min-width: 320px` so content doesn't reflow during transition

## 1.19.1
- Mobile: meta-items now horizontal (label left, value right) — halves the height of each row
- Mobile: phases (Preinfusion / Extraktion) moved from meta-grid into header subtitle area, saving a full row (#5)

## 1.19.0
- Machine firmware version shown next to hostname in shot header (fetched from controller `/api/system/info` on startup, silently ignored if endpoint not available)

## 1.18.9
- Fix: permanently deleted shots added to blocklist — sync never re-fetches them from machine (#1)
- Fix: machine subtitle shows hostname from server (`machineHostname` in `/api/status`), no client-side URL parsing (#9)

## 1.18.8
- Polish: sidebar slides in/out smoothly (0.3s ease transition on width)
- Expand button › fades in/out instead of hard show/hide

## 1.18.7
- Fix: sidebar collapse button ‹ now inline with "Shots" heading (missing `display:flex` on h2)

## 1.18.6
- Polish: sidebar collapse button ‹ styled as proper pill button (dark bg, border, rounded) with hover state

## 1.18.5
- Fix: sidebar collapse button ‹ now visible — color changed from near-black to visible gray, slightly larger

## 1.18.4
- Fix: sidebar collapse (‹/›) now works in HA companion app — removed viewport width guard that prevented collapse when `window.innerWidth ≤ 768`
- Fix: ‹ button flips to › when sidebar is collapsed and back on expand

## 1.18.3
- Trash bin: 🗑 button moves shot to trash instead of permanent delete
- Trashed shots hidden from main sidebar, shown in collapsible Papierkorb section
- Each trashed shot shows days remaining until auto-deletion (30 days)
- Restore (↩) and permanent delete (✕) per trashed shot
- Server: auto-purges expired trash on startup and daily
- Fixes issue #6

## 1.18.2
- Fix: shot delete fetch URL used absolute path (/api/...) — changed to relative (api/...) so requests correctly route through HA ingress

## 1.18.1
- Fix: shot delete used HTTP DELETE which HA ingress proxy blocks — changed to POST /api/shots/:id/delete

## 1.18.0
- Shot delete: trash button in sidebar removes shot + annotation permanently (with confirmation)
- Sidebar collapsible on desktop: ‹/› toggle button gives full-width chart view
- Mobile: chart legend now always visible (compact size on small screens)
- Mobile: meta-grid stays 2-column, tighter spacing — less scrolling before chart

## 1.17.9
- Fix: CSV export now exports only the currently selected shot (not all shots)
- Fix: CSV headers use ASCII only — no more encoding issues in Excel/Numbers
- Fix: CSV filename includes date and profile (e.g. `glp_shot_2026-05-18_Adaptive.csv`)
- New: `exportAllCSV()` available for exporting all shots at once

## 1.17.4
- feat: fullscreen chart (⤢ button) — time and P·Q chart as fullscreen overlay, ideal for landscape on mobile
- fix: Corsair plugin null-check prevents "Cannot destructure property 'x'" error
- fix: Chart.getChart() before each chart creation prevents "canvas already in use" (was causing invisible charts on mobile)
- fix: Chart.js scale ID `temp` → `y1` fixes right Y-axis (was showing max=6 instead of ~98)
- server: Cache-Control no-cache for HTML prevents caching in HA app

## 1.17.0
- fix: Chart.js scale ID `temp` → `y1` — fixes mobile rendering bug (right Y-axis showed max=6 instead of ~98 on Android/HA app)
- fix: debug panel improved — try-catch + "timeout ran" marker for better error diagnosis

## 1.16.0
- Steckdosen-Steuerung: `switch_entity` Konfigurationsoption – ⏻ Button in der Sidebar zum Ein-/Ausschalten der Maschine via HA-Switch
- Live-Tab Sperrung: Live-Ansicht automatisch deaktiviert wenn `switch_entity` konfiguriert und Maschine ausgeschaltet ist
- README: vollständig überarbeitet mit Feature-Tabelle, Konfiguration, HA-Dashboard-Karte, Architekturübersicht

## 1.15.0
- Mobile: Sidebar als Overlay-Drawer von links (HA-Sidebar-Stil) mit Backdrop
- Export: ↓ .shot Button für aktuellen Shot (Decent Espresso Format, Visualizer.coffee-kompatibel)
- DOCS.md: vollständige englische Dokumentation hinzugefügt

## 1.14.0
- Chart-Beschriftung: Druck/Fluss etc. zeigen (A)/(B) nur im Vergleichsmodus
- Sortierung: zweiter Klick auf aktiven Sort-Button kehrt Reihenfolge um (↑/↓)
- Mobile: Tippen außerhalb der Sidebar schließt diese
- Maschinentitel unter dem Shot-Namen zeigt jetzt den konfigurierten Hostnamen dynamisch
- Mobile Chart: erzwungener Resize nach Initialisierung behebt leere Canvas in HA-App
- Röstdatum: Eingabe und Anzeige jetzt im deutschen Format (TT.MM.JJJJ)
- Release-Tags v1.12.0 und v1.13.0 auf GitHub erstellt

## 1.13.0
- Shot-Score in Sidebar: jeder Shot zeigt farbige Score-Pill direkt im Listeneintrag
- Sortierung: Sidebar sortierbar nach Neueste / Score / Bewertung / Dauer
- P·Q Diagramm: zweiter Chart-Tab zeigt Druck vs. Pumpenfluss (Extraktions-Signatur)
- Röstdatum + Frische-Badge: Tage seit Röstung neben Kaffee-Name angezeigt
- Extraction Yield (EY %): automatisch berechnet wenn TDS und Dosis eingetragen
- Mahlgrad-Empfehlung: Hinweis basierend auf Bezugsdauer und Channeling-Erkennung
- Fix: Verbindungsfehler in Sidebar unterscheidet jetzt zwischen Netzwerkfehler (mit Retry-Button) und JavaScript-Fehlern

## 1.12.0
- Mobile: Hamburger-Icon (☰/✕) links in der Sidebar-Kopfzeile ersetzt den Text-Toggle-Button
- Fix: Shot-Score wird nicht mehr für Test-/Leerlauf-Shots angezeigt (Score setzt aktiven Extraktionsdruck ≥5 bar voraus)

## 1.11.1
- DOCS.md: Shot-Score-Berechnung vollständig dokumentiert (Faktoren, Gewichtungen, Farbskala)

## 1.11.0
- Shot-Score (0–100): automatisch berechnet aus Extraktionsdruck, Temp-Stabilität, Dauer, Ratio und Channeling
- Phasen-Visualisierung: deutlichere Hintergrundzonen + farbige Pill-Labels im Chart
- Responsive / Mobile: einklappbare Sidebar, kompaktes Layout, Auto-Collapse beim Shot-Auswahl
- Sidebar-Toggle-Button (mobile)

## 1.10.2
- Neues Add-on Icon: Druckprofil-Kurve über Espresso-Cup (icon.png, 512×512)

## 1.10.1
- Phasen-Visualisierung im Chart: Preinfusion (blau) und Extraktion (orange) als Hintergrundzonen mit Trennlinie und Labels

## 1.10.0
- Suche/Filter in der Shot-Seitenleiste (nach Profil, Kaffee, Mühle)
- Dose → Yield → Ratio-Berechnung (z.B. 18g → 36g · 1:2.0)
- Temperatur-Stabilität (±σ) als Metrik in der Shot-Ansicht
- Phasen-Erkennung: Preinfusion und Extraktion mit Zeitangaben
- Channeling-Warnung bei plötzlichem Druckabfall (>1.5 bar)
- CSV-Export aller Shots mit Annotationen
- Live-Modus: Shot-ID nach Bezugsende eingeblendet + automatische Shot-Liste aktualisiert
- server.js: Poll-Stacking-Guard verhindert gestapelte Requests
- server.js: Validierung eingehender Shot-Daten vom Controller

## 1.9.0
- Live-Modus: Controller direkt via `/api/system/status` abfragen statt HA-Sensoren – sofortige Brew-Erkennung ohne 30s Delay
- HA-Integration im Hintergrund (30s) für Auto-Sync via `latest_shot_id`

## 1.8.0
- HA-Sensor-Integration für Live-Modus: `brew_switch`, Druck, Temp, Gewicht, Shot-ID
- Auto-Sync bei steigender `gaggiuino_latest_shot_id`

## 1.7.1
- Fix: EACCES-Fehler beim Lesen von `/data/options.json` behoben (non-root User entfernt)

## 1.7.0
- Sicherheits-Audit: XSS-Schutz, Body-Limit, URL-Validierung, Shot-ID-Bounds
- HA best practices: `homeassistant_api: true`, Ingress-Konfiguration
- Vollständige Dokumentation (DOCS.md) und README aktualisiert

## 1.6.0
- Live-Modus: Echtzeit-Anzeige während eines laufenden Bezugs (SSE)
- Notizen-Panel unter den Chart verschoben
- Live-Polling via SSE-Endpoint `/api/live`

## 1.5.0
- Kaffee-Notizen: Bohne, Mühle, Mahlgrad, Dosis, Freitext
- Sternebewertung (1–5) pro Shot
- App-Icon und Favicon

## 1.4.0
- `machine_url` und `sync_interval` konfigurierbar über HA Add-on Optionen
- UI-Verbesserungen: Ladezustände, Leer-Zustand, Sidebar-Verbesserungen
- Dokumentation (DOCS.md, README.md)

## 1.3.9
- Fix: Ingress-Kompatibilität für relativen API-Pfad
- Persistenz: Daten unter `/data` gespeichert

## 1.3.6
- Fix: API-Endpunkt für Ingress-Kompatibilität angepasst

## 1.2.0
- SD-Karten Sync via Gaggiuino HTTP API

## 1.0.0
- Erste Version: Lokales Dashboard für die Gaggiuino-Espressomaschine
