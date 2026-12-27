> **Language:** **English** | [Deutsch](Usage-de)

# Usage

## Shot archive

![Shots view with pressure, flow, weight and temperature](images/shots.png)

New shots appear by themselves, on the default machine a few seconds after the brew. Open **Shots** and pick one from the list. On a phone, the list opens with the menu button at the top left.

The shot page shows, from top to bottom:

- **Verdict:** the score, one sentence on what to change, and the difference to your previous shot with the same profile
- **Figures:** dose, yield, ratio and time
- **Chart:** pressure, flow, weight and temperature; the previous shot appears as a dashed line
- **Notes & Rating**, **Coffee** and **Process**

Above the list you can search by profile, bean or grinder and sort by date, score, rating or duration.

### Notes

Stars and taste are right on the page; **All notes** opens the rest. There is no save button: GLP saves a moment after you stop typing and shows **Saved**.

| Field | Good to know |
|---|---|
| Bean | Fills in grinder, grind setting and dose from that bean's earlier shots |
| Dose | Needed for the ratio |
| TDS | Needed for the extraction yield, measured with a refractometer |
| Taste | Improves the grind advice; never changes the score |

**↩ Clone last** fills in the setup again; with a known bean it uses that bean's earlier shots.

### Frozen portion on a shot

If the bean has frozen portions, you choose which one you used, or "not frozen". GLP adjusts the remaining count in the [Coffee Library](Coffee-Library) and marks the shot with ❄.

### Shot photo

Add a photo in the notes, move and zoom it, and confirm with **Apply**. GLP keeps the original, so you can change the crop later with **Crop photo**.

### Share card

**Share** creates a picture of the shot with score, chart and bean, square or in story format.

### Downloads

The ⋯ menu of a shot offers:

- **Download .shot file:** the shot with all curves in the Decent Espresso format, for example for [Visualizer](https://visualizer.coffee/)
- the brewing profile of the shot as a file
- all shots as a CSV table, one line per shot, for Excel or LibreOffice

## Live mode

1. Open **Live**. If the machine has a power switch in Home Assistant, the tab only appears while the machine is on.
2. Choose bean, dose and grinder under **Set up shot** if you like. Fields you leave alone get your shot logging defaults. GLP writes both onto the finished shot.
3. Start the brew at the machine. Chart and timer start by themselves.
4. Rate the shot with stars and a taste tag when it is done.

Between shots, the tab shows temperature, pressure, water level and the warm-up countdown.

## Compare mode

1. Open a shot and click the compare button ⇄.
2. Pick the second shot from the list.

The page names the shots A and B, says which one scored higher and lists the differences in recipe, process and result.

## Extraction yield (EY)

EY = (beverage weight × TDS %) / dose

| Color | Range | Meaning |
|---|---|---|
| Green | 18–22 % | Usual espresso range |
| Yellow | 16–18 % or 22–24 % | Slightly under- or over-extracted |
| Red | below 16 % or above 24 % | Clearly under- or over-extracted |

## Deleting shots

Delete moves a shot to the **Trash** at the bottom of the shot list. There you can restore it or delete it for good. After 30 days GLP deletes it by itself.

A deleted shot does not come back with the next sync, even if it is still on the machine.
