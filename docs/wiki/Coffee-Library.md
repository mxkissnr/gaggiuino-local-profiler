> **Language:** **English** | [Deutsch](Coffee-Library-de)

# Coffee Library

The **Library** tab holds your beans, grinders, baskets, puck screens, milk, recipes and machine profiles. What you store here you can pick for every shot. Changes to an existing entry are saved by themselves.

![Coffee library with bean cards](images/library.png)

## Beans

Add a bean by hand, or let GLP fill in the form: see [Bean Import](Bean-Import). Only the name is needed. **Save and add bag** also asks for the bag with its weight and roast date.

Your beans stand on a **Shelf**, or in a compact **List**:

- Opened beans come first, then the rest of your stock.
- Empty and archived beans move to **Empty & archive** at the bottom.
- You can search by bean, roaster or origin, filter by espresso, filter or decaf, and sort.

Tap a bean to open its page. There you find its bags and details, **Shot log**, **New bag** and **Freeze**. The ⋯ menu holds everything else, for example edit, compare, QR code, guided dial-in, archive and delete.

![Bean detail sheet with bags, stock and actions](images/bean-sheet.png)

### Archive or delete

**Archive** takes a bean out of the pickers and the Order Card. Its shots and statistics stay, and **Restore** brings it back. GLP offers this when a bean is empty; a new bag with stock restores it by itself. Delete removes the bean for good.

## Bags and stock

A bean can have several bags: the current one, full ones waiting, and past ones. Drag the waiting bags to change their order. Every shot with a dose is deducted from the current bag. Use **Adjust stock** or **Mark as empty** when the numbers do not match.

### Freshness

The badge on a bean shows the days since roasting and whether the coffee is still degassing, at its peak or fading. Change the limits under **Settings → Bean freshness**, for each roast level if you like. A single bean can have its own best range. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#bean-freshness)

### Freezing portions

**Freeze** stores one or more weighed portions of a bag, also with a past date. Frozen coffee ages at one twentieth of the normal speed: 20 days in the freezer count as one. Each portion shows its own age. You can assign a portion to another bag later. Thaw portions one at a time, and [choose the portion at the shot](Usage#frozen-portion-on-a-shot).

A bean with frozen portions shows how much is loose and how much is frozen. Its stock bar covers both: loose in the accent colour, frozen in ice blue. Untouched bags are not part of it, they stay listed as full.

## What GLP learns about a bean

| Shown on the bean | Needs |
|---|---|
| Average star rating | one rated shot |
| Last used grinder and grind setting | one shot with notes |
| Best grinder and grind setting, by average score | 3 shots with the same combination |
| Proven profiles, by star rating | 3 rated shots with the same profile, averaging 4 stars |

You can pin a profile yourself. A bean without its own proven profiles gets suggestions from similar beans.

**Brew recommendation:** temperature and ratio entered at a bean become the target for its [score](Shot-Score).

**Compare** puts two beans side by side: results, grind setting, aromas and price per shot.

**Mixed shots:** a shot can use up to four beans, each with its own grams. Every bag is deducted by its share. Mixed shots do not count towards the figures of a single bean.

## Aromas

Tasting notes appear on a flavor wheel based on the SCA/WCR Coffee Taster's Flavor Wheel. Tap the small wheel on the bean's page to open the large one, and tap a section to zoom in. Notes the wheel does not know are listed below it.

![Interactive flavor wheel for a bean](images/flavor-wheel.png)

## Photos and stickers

Choose a photo or take one; the camera needs HTTPS. GLP keeps the original, so you can crop it again later.

**Cut out as sticker** removes the background. This happens in your browser, and the photo is not uploaded anywhere. The first time, GLP downloads the models for it from GitHub (about 60 MB). [Without internet](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#features) you can add them by hand.

## Grinders

A grinder can have a burr type, a purchase date and a photo. Three things help with the grind advice and maintenance:

- **Grind scale:** tells GLP which settings exist: clicks, stepless, or a dial such as `8.3` or `1.2.3`. **Common layout** fills in the usual dials. [Details](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#grind-scales)
- **Zero point:** enter the new one after cleaning or adjusting. GLP converts earlier settings, so the advice still fits.
- **Burr wear:** counts shots and grams since the last change. **Burrs replaced** starts again at zero.

## Baskets, puck screens, milk and recipes

- **Baskets** have a wall type and a shape, **Puck Screens** a thickness. Both can be chosen at a shot, and [Analytics](Analytics) compares them.
- **Milk** can be chosen at a shot.
- **Recipes** store dose, yield, time, water and steps, also for V60, AeroPress, French press, moka pot and cold brew.

## Machine profiles

The **Profiles** tab shows the profiles of the selected machine. You can create, edit, duplicate and delete them there. See [Features](Features#profiles) and the [profile editor](https://github.com/mxkissnr/gaggiuino-local-profiler/blob/main/gaggiuino-local-profiler/DOCS.md#machine-profile-editor).
