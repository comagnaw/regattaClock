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
- **Per machine**, in the app's preferences, as the HSC's is today. Every
  persona on the machine reads it. A list kept in a shared folder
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
  - its **aliases**, one per line, with **Add** and remove;
  - its **former names**, each with the day the new name began (the
    `renamed` table), with **Add** and remove.
- **Add School**, **Delete School**, **Rename** (the old canonical name
  becomes an alias, so nothing stops matching).
- **Save** writes the file; **Cancel** leaves it. The rules `Parse`
  already enforces are checked as you type - an alias claimed by two
  schools, a blank name, a date that isn't a date - and block Save with
  the reason.
- **New...** starts a list empty, or from the schools of the regatta open
  (the PFT's Heat Sheet names, the HSC's RegattaCentral names), each its
  own school, ready to merge by turning names into aliases.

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
3. *The editor:* the window, New... from a regatta.
4. *Fix it where it is found:* the HSC chip and the PFT's unmatched names.

**When:** after the HSC is in `develop` - the setting and the editor
change both personas, and the HSC is still on its proof-of-concept branch
until then.

## Questions for the author

1. **Per machine, or per regatta?** The plan makes the setting per machine
   (one list for everything this computer does), with a shared folder for
   agreement across machines. The PFT's per-regatta choice today allows a
   different list for each regatta - is that ever wanted?
2. **Who edits?** Any persona, or only the RD's or PFT's machine? (The file
   is shared; the plan lets any persona edit it.)
3. **Former names in the editor:** needed from the start, or aliases
   first? Former names matter only to the web results across years.
4. **Shipped starting list:** offer the archive's list as an example to
   start from, as the heat-sheet-metadata design suggested?
