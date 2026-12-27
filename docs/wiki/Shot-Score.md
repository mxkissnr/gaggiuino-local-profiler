> **Language:** **English** | [Deutsch](Shot-Score-de)

# Shot Score

Every shot gets a score from 0 to 100. It tells you how close the shot came to its targets, not how the coffee tasted. Your stars and taste notes never change it.

| Color | Score | Meaning |
|---|---|---|
| Green | 88–100 | Excellent |
| Yellow-green | 75–87 | Good |
| Amber | 60–74 | Solid |
| Orange | 45–59 | Room for improvement |
| Red | 0–44 | Something went wrong |

## What counts

| Part | Weight | Full points | Needs |
|---|---|---|---|
| Pressure | 25 | 7–9.5 bar on average | |
| Temperature | 20 | steady and on target | |
| Time | 20 | 25–35 s, or the [target time of the profile](Features#target-time-per-profile) | |
| Ratio | 20 | 1:1.8 to 1:2.5, or the bean's own ratio | dose |
| Extraction yield | 20 | 18–22 % | dose and TDS |
| Channeling | 15 | no sudden pressure drop | |

If a part is missing, the others count for more. So a shot without a dose still gets a score.

- **Pressure:** only values from 5 bar count, so pre-infusion does no harm. A shot that stays below 5 bar is compared with the pressure its profile asks for. If the profile sets none, this part is left out.
- **Temperature:** the target is the one of the profile. Without it, the bean's recommendation counts, and otherwise 90–96 °C.
- **Channeling:** a drop of more than 1.5 bar within a short time during extraction gives 20 instead of 100 points for this part.

Set the bean's temperature and ratio in the [Coffee Library](Coffee-Library#what-glp-learns-about-a-bean).

## Much too short or too long

A shot far outside the time window cannot get a good score, even if everything else is right:

| Time, with the usual 25–35 s | Highest score |
|---|---|
| below 23 s or above 42 s | 74 |
| below 18 s or above 50 s | 59 |

If a GaggiMate profile ends the shot by time, the time does not count at all.

## When there is no score

- The shot was shorter than 8 seconds. It then counts as aborted and is left out of the statistics too.
- No water flowed, or there is no pressure curve.
