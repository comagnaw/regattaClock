# Regatta history on Google Sites (Apps Script)

Put the [regatta history](../README.md) on your Google Sites website: the same page as the local prototype, served by its own Google Apps Script web app.

It's a **side project**, separate from the results:

- a **separate Apps Script project** from the [results web app](../../google-sites/README.md), so neither can affect the other;
- it **reads** the same private Drive folder of `results-*.json` files, and never writes to it;
- it never uses an athlete's name.

## How the pieces fit

```text
  Drive (deploying account)                 Apps Script (this project)                  Public
  ─────────────────────────                 ──────────────────────────                  ──────
  regattaClock Results/  (PRIVATE)  ──read──►  rebuild()   nightly, or by hand
    results-*.json                              │  HistoryBuild.gs builds the history
                                                ▼
  My Drive/regatta-history.json  ◄──saves──  (the script's own file)
                                                │  read through a cache
                                                ▼
                                             doGet()  ──► History.html  ◄── /exec?view=boats&boat=8%2B
                                                              │
                                                              ▼  embedded
                                             Google Sites "History" page
```

| File | Where it comes from | What it does |
| --- | --- | --- |
| `Code.gs` | this folder | `doGet` serves the page with the history inside it. `rebuild` builds and saves the history; `checkSetup`, `installNightly` and `removeNightly` are run from the editor. |
| `HistoryBuild.gs` | a copy of [`../history.js`](../history.js), **unchanged** | Builds the history. The same code as the local prototype. Apps Script won't let a script and an HTML file share a name, hence not `History.gs`. |
| `History.html` | a copy of [`../history.html`](../history.html), **unchanged** | The page. `Code.gs` fills its two empty `application/json` blocks. |
| `appsscript.json` | this folder | The manifest: the Drive API service, the scopes and the web-app settings. |

**Points about the design:**

- **Visitors never wait for a build.** Building reads every results file, which takes about a minute for 100+ regattas. So `rebuild` saves the result to one Drive file, `regatta-history.json`, and a visit only reads that file, through a 6-hour cache. A page view is one short execution.
- **Rebuilt nightly, only when something changed.** The nightly check lists the results folder (one Drive call) and rebuilds only if a results file was added or changed since the last build. To see a regatta the same day, run `rebuild` from the editor.
- **It can't change the results.** It reads Drive with read-only access. Its only write access is `drive.file`, which covers just the files the script itself created: its `regatta-history.json`.
- **The rules are the prototype's.** What counts as a boat, a seat or a placing is in [`../README.md`](../README.md#what-it-counts).

## Setup

You need the results folder's ID: the same `FOLDER_ID` as in the results web app's `Code.gs`. Use the **same Google account** that owns that folder.

1. Go to [script.google.com](https://script.google.com) → **New project**, and name it, for example, *regattaClock History*.
2. Replace the contents of `Code.gs` with this folder's `Code.gs`, and set `FOLDER_ID` at the top.
3. Choose **+** next to *Files* → **Script**, name it **`HistoryBuild`** (not `History`: that name is the page's), and paste in all of [`../history.js`](../history.js).
4. Choose **+** → **HTML**, name it **`History`**, and paste in all of [`../history.html`](../history.html). Leave its two empty `<script type="application/json" …></script>` lines as they are: the script fills them.
5. Under **Project Settings**, tick *Show "appsscript.json" manifest file*, then replace that file's contents with this folder's `appsscript.json`. Change `timeZone` if needed. This turns on the **Drive API** service, which this project needs.
6. In the editor, choose **`checkSetup`** and **Run** it. Approve the permission prompts. The log lists each season's regattas, races and boats, and where the history was saved.
7. Run **`installNightly`** once, so the history keeps up with new results by itself.
8. **Deploy → New deployment**, gear → **Web app**:
   - *Execute as:* **Me**
   - *Who has access:* **Anyone**

   Choose **Deploy** and copy the **Web app URL**. It ends in `/exec`.
9. Open that URL in a **private / incognito window**. You should see the history with no Google sign-in.
10. On your Google Sites site, add a page (for example **History**), **Insert → Embed → By URL**, paste the `/exec` URL, choose **Whole page**, make the embed tall, and **Publish**.

## After a regatta

Nothing to do: the nightly check picks up the new results file. To see it sooner, open the project and **Run** `rebuild`. The page shows the new history on its next load.

## Linking to a view

The `/exec` URL opens on a view when given one, and it updates as visitors click around (outside a Sites embed), so the address can be copied and shared:

| Parameter | Values | Example |
| --- | --- | --- |
| `view` | `schools`, `boats`, `participation`, `seasons`, `regattas` | `…/exec?view=seasons` |
| `boat` | a boat class, with `view=boats` (`+` is written `%2B`) | `…/exec?view=boats&boat=8%2B` |
| `season` | a season | `…/exec?view=schools&season=2025` |
| `school` | text to filter schools by | `…/exec?school=yorktown` |

As with the results page, the Sites embed's address is fixed when you insert it. To link from the site to one view, embed that view's `/exec` URL on its own page.

## Updating the code later

When `history.js`, `history.html` or `Code.gs` changes, paste the new versions into `HistoryBuild.gs`, `History.html` and `Code.gs`, run `rebuild` (the counting rules may have changed), then **Deploy → Manage deployments → edit (pencil) → Version: New version → Deploy**. That keeps the same `/exec` URL. **New deployment** would create a new URL and break the Sites embed.

## Troubleshooting

| Symptom | Likely cause | Fix |
| --- | --- | --- |
| The page says "The history has not been built yet" | `rebuild` hasn't run, or it failed | Run `checkSetup` and read its log |
| "Set FOLDER_ID in Code.gs" | `FOLDER_ID` is still the placeholder | Set it to the results folder's ID |
| "History.html is missing its history-data or history-start block" | `History.html` was edited, or is an old copy | Paste [`../history.html`](../history.html) again |
| "Drive is not defined" | The Drive API service is off | Paste this folder's `appsscript.json` again (setup step 5) |
| A new regatta doesn't appear | The nightly check hasn't run yet, or isn't installed | Run `rebuild`; check **Triggers** in the sidebar for `rebuildIfChanged` |
| `regatta-history.json` was deleted | The next build creates a new one | Run `rebuild` |

## Limits

- **Build time:** about 0.3–0.5 s per results file, so a few minutes would take well over 300 regattas. Apps Script stops a run at 6 minutes; that's decades of regattas away at today's pace.
- **Visitors:** each view is one short execution, and the history page sees far less traffic than results on race day. The [results page's capacity notes](../../google-sites/README.md#capacity-and-rate-limits-a-risk-for-large-regattas) apply in principle, but are unlikely to matter here.
- **Size:** the history for 115 regattas is about 0.5 MB (46 KB compressed in the cache), embedded in the page.
