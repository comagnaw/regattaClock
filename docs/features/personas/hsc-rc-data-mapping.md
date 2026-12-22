# Heat Sheet Creator: what RegattaCentral provides

Status: **investigation, step 1 of 3** (data mapping). Part of exploring the
[Heat Sheet Creator](new/heat-sheet-creator.md) (HSC): can a heat sheet in
today's [standard layout](../heat-sheet-metadata.md) be drafted from
RegattaCentral (RC) data, and what does the Regatta Director (RD) still have
to decide? RC's write API is still unsupported, so only RC's **read** side is
in scope.

Method: one real regatta, the 2026 Polar Bear. Its RC data (`bulk.json` and
every event's `entries-<id>.json`, captured with `cmd/rcprobe`) was compared
lane by lane with the heat sheet the RD actually ran, read through the app's
own `internal/reader` and matched through the school list
(`internal/schools`). The captures stay in the git-ignored
`internal/regattacentral/testdata/` because they hold birthdates and contact
details; this doc records structure and counts only.

## Summary

- **Every lane traces back to RC.** All 104 heat-sheet lanes match an RC
  entry: 98 in their own event, 6 in a race the RD combined from two events.
  The only RC entries without a lane are the 3 RC marks Scratched.
- **RC has entries and crews, not a race plan.** No races, flights, lanes or
  start times (`races` and an event's lanes are empty). Everything that turns
  entries into races is the RD's work today.
- **School names need one alias per school, once.** 17 of RC's 27
  organizations match the school list as-is; the other 10 match once their RC
  spelling is added as an alias (`"Battlefield Crew"` for Battlefield). Every
  school was already in the list.
- **RC's `seed` is not the heat sheet's seed.** It is the boat letter
  (`A`/`B`). The heat sheet's seed is the coaches' ranking, collected through
  the season from outside RC; the HSC operator enters it.
- **Every entry can be named by its stroke.** RC's `entryLabel` is the
  stroke - the highest-numbered seat - for all 107 entries. Naming each
  entry `I. Surname` from it, as larger regattas do, replaces the A/B
  letter and tells two boats from one school apart.

## Privacy

Entrants sign waivers covering their names, so rower names may appear on a
heat sheet and anything published from it. What must **never** leave RC's
data is personal contact and identity detail: **birthdates, email
addresses, phone numbers** and postal addresses (participants' `birthdate`;
contacts' and organizations' email, phone and address fields). A draft
reads only the fields in the tables below; the raw captures, which hold all
of it, stay git-ignored and are never committed.

## What RC provides

From `GET /regattas/{id}/bulk` and `GET /regattas/{id}/events/{id}/entries`:

| RC data | Fields used | Notes |
|---|---|---|
| Regatta | `name`, `regattaDates`, `venue` | Name and date for the heat sheet's header. |
| Events (28) | `eventId`, `title`, `sequence`, `gender`, `athleteCountExcludingCox`, `coxed`, `sweep`, `status` | Titles are written inconsistently (`W-Jr 1x`, `W-JR-4x`, `W - 3 - 4+`); folding case, spaces and dashes makes them comparable with the heat sheet's class codes. `finalRaceTime` is not a usable start time. |
| Organizations (27) | `organizationId`, `name`, `abbreviation`, `officialName` | Matched to the school list by `name`. |
| Entries (107) | `entryId`, `eventId`, `organizationId`, `seed`, `status`, `composite`, `entryParticipants` | `seed`: `A` 105, `B` 1, empty 1. `status`: OK 104, Scratched 3. No composite entries at this regatta. |
| Crew | `entryParticipants[]`: `type` (rower, coxswain, coach), `sequence`, `name` | Full crews by seat. |
| Entry label | `entryLabel` | The stroke's `Surname, I.` for every entry: always the highest-numbered rower seat (1x seat 1, 2x seat 2, fours seat 4, eights seat 8). |
| Participants (721) | names, **birthdate**, gender, club | Not needed: crews come from the entries. Birthdates must never be used or written. |
| Contacts | **email, phone, address** | Never used or written. |

## Heat-sheet field by field

| Heat sheet | From RC | Who decides |
|---|---|---|
| Regatta name, date | yes (`name`, `regattaDates`) | — |
| Which boats race | yes: the event's entries, less Scratched | — |
| School name | yes, through the school list | the list's aliases (once per school) |
| Event / class code (`M-2-4+`) | yes, from the event title, normalized | — |
| Entry name: stroke `I. Surname` | yes (`entryLabel`, the stroke) | — (proposed for every entry, replacing A/B) |
| A/B boat | yes (`seed` letter) | not needed once entries carry the stroke's name |
| Scratched (SCR) | yes (`status` Scratched) | entries scratched after the draw are the HSC operator's edit |
| Exhibition (EXH) | **no** | RD (3 boats here) |
| Seed (coaches' ranking) | **no** — RC's `seed` is the boat letter | HSC operator, from the coaches' rankings |
| Combining small events | **no** | RD |
| Flights | **no** | RD |
| Race order, start times | **no** | RD |
| Lanes | **no** | RD |

## What the RD decided at this regatta

These are the parts a draft would have to propose and the RD confirm or
change:

- **Combining small events.** Events with no or one boat do not race on
  their own. Six RC events had no entries (three of the four single-scull
  events, both junior doubles, M-3-4+); the one junior single raced in the
  M-2x race, with Info naming its event. The W-1-4x and
  W-Jr-4x boats shared one race, `W-4x`; an M-1-4x boat raced as an
  exhibition in the M-Jr-4x race; the one W-3-4+ boat raced in the W-2-4+
  race; the one W-Jr-8+ boat raced in a W-2-8+ flight. Two-boat events did
  race on their own (W-Jr-4+).
- **Flights of at most five.** Events of more than five boats split into
  balanced flights: 13 → 5/4/4, 14 → 5/5/4, 10 → 5/5, 8 → 4/4, and 7
  (with the merged W-Jr-8+ boat) → 3/4.
- **Lanes from the middle.** 2–5 for four boats, 1–5 for five, 2–4 for
  three, 3–4 for two. Lane 6 was used once.
- **Order and times.** 25 races from 09:00, every 8 minutes. The order
  follows neither RC's event sequence nor its titles: second- and
  third-boat events first, then small boats, junior and first fours, the
  second and first eights, and the junior eights last.
- **Which flight a boat goes in, and its lane** are not explained by RC data
  alone; seeds (the coaches' rankings) are the likely input.

## School list

Matching through the school list worked for every organization once these
RC spellings were added as aliases to the schools they already had:

| RC `name` | School |
|---|---|
| Battlefield Crew | Battlefield |
| Bishop Ireton HS | Bishop Ireton |
| Broad Run Crew | Broad Run |
| Colgan High School | Colgan |
| Independence Crew | Independence |
| Justice High | Justice |
| Robinson Crew Boosters Club | Robinson |
| Rock Ridge Crew | Rock Ridge |
| St. Johns College HS | St. John's |
| West Potomac Crew Boosters | West Potomac |

RC's `abbreviation` is not usable instead: several are codes no one prints
(`SHARKS` for Colgan, `WHR` for Woodson).

## What this means for the next steps

- **A draft heat sheet from RC is realistic** for the parts RC holds:
  regatta details, every event's boats, schools, each entry's stroke name,
  crews, and scratches. That is the copying an RD does by hand today.
- **Naming every entry by its stroke** (`I. Surname`, from `entryLabel`)
  goes further than today's heat sheets, which name only the rowers of
  singles and doubles, and replaces the A/B letter. Where it lives in the
  heat sheet (the Info row, which feeds the app's Info and the web
  results) is for the prototype to settle.
- **The race plan is the RD's**, and a draft can only propose it: combining
  small events, flights, order, times and lanes. The rules observed above
  (merge events of fewer than two boats into a compatible race, flights of
  at most five, lanes from the middle, 8-minute spacing) are a reasonable
  starting proposal, with the RD's edits as the real decision.
- **Seeds and exhibition marks are HSC-operator input**, outside RC.

Step 2 is a command-line prototype that writes such a draft in the standard
layout, checked by reading it back through `internal/reader`; step 3 decides
where the HSC lives (its own persona or an RD action) and whether the plan is
edited in Excel or in the app. See
[new/heat-sheet-creator.md](new/heat-sheet-creator.md).
