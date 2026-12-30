# School list: one setting, edited in the app

**Status: plan, for review (2026-12-30).** Not built. To follow the Heat
Sheet Creator (HSC) into `develop`: it touches the Primary Finish Timer
(PFT) and the app's Configuration screen, not only the HSC.

## Why

The school list (`schools.json`) says what each school is called on the
sheet and in the published results: its canonical name, the aliases it
turns up under ("TC Williams", "TCW"), and its former names with the day
each changed. Two personas use it today, and more could. It works, but:

- **Each persona keeps its choice in a different place**, chosen in a
  different window (below), so a machine can be set up one way for one
  persona and another way for the next.
- **Editing it means writing JSON by hand.** Approachable for a developer;
  not for a volunteer at the regatta, who is the one who finds a new alias
  on race day.

## Today

The **data model is already one**: both personas read the same format
through the same code, `internal/schools` (`Load`, `Parse`, `Match`,
`FormerName`, `Schools`). Matching ignores case, periods, apostrophes,
hyphens and extra spaces, and keeps a trailing boat letter (A to F) with
the entry.

| | PFT | HSC |
| --- | --- | --- |
| What for | The web results: school names lined up across years, former names by the regatta's date | The heat sheet: RegattaCentral's names turned into the sheet's; the Not in School List warning; the write-in school picker; telling a school's boats apart |
| Chosen in | Publish Destinations dialog | Format & Times tab |
| Kept in | `finish.json`, per regatta (the session's shared record) | The app's preferences, per machine |
| Without a list | Names publish as the Heat Sheet prints them | Names print as RegattaCentral has them |

Two consequences of the split:

- The PFT's path is written into the regatta's `finish.json`, which other
  machines in the session read - but the path is this machine's, and may
  not exist on theirs.
- Changing the list for one persona leaves the other pointing at an older
  file.

## Proposal

### 1. One setting, in Configuration

- A **School list** row on the app's **Configuration** screen (the app
  menu's Configuration item): the file chosen, **Choose...**, **New...**,
  **Edit...** and **Clear**.
- **Per machine** (author, 2026-12-30), in the app's preferences, as the
  HSC's is today. Every persona on the machine reads it; a regatta no
  longer chooses its own. A list kept in a shared folder
  (OneDrive) gives every machine the same names.
- The PFT's Publish Destinations dialog and the HSC's Format & Times tab
  stop choosing it: each shows which list is in use, with a link to
  Configuration.
- **Moving over:** on first run, a machine with no setting takes the HSC's
  existing preference, or else the open regatta's `finish.json` value, so
  nothing is lost. `finish.json` keeps recording the list a publish used
  (its name, for the record) but no longer chooses it.

### 2. A School List editor

A window, opened by **Edit...** (and **New...**), for the file in use:

- **Schools** on the left, searchable; the chosen school on the right:
  - its **canonical name** - what prints;
  - its **aliases**, one per line, with **Add** and remove.
- **Former names come later** (author, 2026-12-30: aliases first). They
  matter only to the web results across years; until the editor has them,
  a list's `renamed` table is kept as it is on save and edited by hand.
- **Add School**, **Delete School**, **Rename** (the old canonical name
  becomes an alias, so nothing stops matching).
- **Make Printed Name** on an alias (author, 2026-12-30): the alias becomes
  the school's canonical name - the one that prints - and the old canonical
  name becomes an alias. A school listed as **MP**, with aliases "Melrose
  Place" and "Melrose Place Crew", becomes **Melrose Place**, with aliases
  "MP" and "Melrose Place Crew": every name still matches, only the printed
  one changes. In the file this changes the school's key; the editor moves
  its aliases (and, once the editor has them, its former names) with it.
- **Save** writes the file; **Cancel** leaves it. The rules `Parse`
  already enforces are checked as you type - an alias claimed by two
  schools, a blank name - and block Save with the reason.
- **Any persona can edit it** (author, 2026-12-30): the file is shared, and
  whoever finds a new alias adds it.
- **New...** starts a list empty, or **seeded** from a regatta (author,
  2026-12-30: a shortcut, so a new list doesn't start from nothing):
  - *HSC:* the open draft's **RegattaCentral download** - its
    organizations' names, and the labels of composite crews;
  - *PFT:* the open regatta's **Heat Sheet** - the School column, with a
    trailing boat letter (A to F) taken off, so "Lakeside Crew B" seeds
    "Lakeside Crew".

  Each distinct name becomes its own school, with no aliases. The creator
  then shapes it: **Merge Into...** on a school makes it an alias of
  another (its own aliases follow), and Make Printed Name picks which
  spelling prints.
- **Likely the same school** - the editor marks names that differ only in
  the words schools add and drop ("High School", "HS", "Crew", "Rowing",
  "Rowing Club", "Club") or in case and punctuation, and offers each pair
  as a one-click merge. A suggestion, never done for them.
- **Add from a regatta** does the same into the list in use: names it
  doesn't match yet come in as new schools, marked, for the creator to
  merge or keep - so a list grows regatta by regatta.

### 3. Fix it where it is found

The two places that already find unknown names offer to add them:

- *HSC:* the **Not in School List** chip lists RegattaCentral names the
  list doesn't know; each gets **Add to School List...** - as an alias of
  an existing school (picked), or as a new school.
- *PFT:* names a publish left unmatched (logged today) are listed after a
  publish with the same action.

Both open the editor at that name, so the change is saved to the same
file every persona reads.

### 4. The file stays the file

- Same format, so the archive tool's list, a hand-edited list, and one the
  editor wrote are interchangeable.
- `internal/schools` gains a writer: `Save` keeps the file's keys in a
  stable order and keeps its `_comment` keys, so a hand-written note
  survives an edit in the app.
- Writes are atomic (a temporary file, then a rename), so a list half
  written never exists - two machines editing one shared list at once is
  last-save-wins; the editor reloads before saving and warns when the file
  changed under it.

### What changing a printed name touches

Rename and Make Printed Name change what prints from then on; nothing
already made changes by itself:

- **Published results** already written keep the name they were published
  with; the next publish uses the new one. This is not a school changing
  its name (that is the former-names table, by date): it is the list
  preferring another spelling, so it applies to every regatta published
  from now on.
- **HSC drafts** hold the printed name on each placed lane. A draft that
  follows its settings is built again and takes the new name. In a
  hand-edited draft the lanes keep the old one until the HSC accepts it:
  the plan is for the draft to notice a lane whose school the list now
  prints differently and offer to update them all at once (step 4).

## Existing code to build on

- `internal/schools`: the model, matching and former names - add `Save`
  and an editable form of the list.
- The Configuration screen (`r.config`): the setting's new home.
- The HSC's Not in School List chip (`draftSummary`) and the PFT's
  unmatched-name logging in `publish_results.go`: the "add it" entry
  points.
- `internal/text` factories for the editor's labels; strings in
  `internal/common`, per AGENTS.md.

## Plan

1. *The model:* `schools.Save` and an editable list; the moving-over rule;
   tests (round trip, comments kept, the `Parse` rules on save).
2. *The setting:* the Configuration row; the PFT and HSC reading it; their
   own choosers replaced by "in use: ... (Configuration)".
3. *The editor:* the window - schools, aliases, Rename, Make Printed
   Name, Merge Into - New... seeded from the HSC's RegattaCentral download
   or the PFT's Heat Sheet, Add from a regatta, and the likely-same
   suggestions.
4. *Fix it where it is found:* the HSC chip and the PFT's unmatched names;
   a hand-edited HSC draft offering to take a changed printed name.
5. *Later:* former names (the `renamed` table) in the editor.

**When:** after the HSC is in `develop` - the setting and the editor
change both personas, and the HSC is still on its proof-of-concept branch
until then.

## Decided (author, 2026-12-30)

1. **Per machine:** one list for everything a computer does; a shared
   folder keeps machines in agreement. A regatta no longer chooses its own.
2. **Any persona** can edit the list.
3. **Aliases first:** former names in the editor come later.
4. **No list ships with the app:** each deployment starts its own (empty,
   or from a regatta's schools). The list made by hand for testing is not
   an example to ship.
