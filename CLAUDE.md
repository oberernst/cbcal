# CLAUDE.md

Go, in `tool/`. `README.md` has the design and the setup.

```sh
cd tool && go test ./internal/<package>   # targeted; CI runs the rest
cd tool && gofmt -w .
```

- `tool/internal/parse/testdata` holds pages and files as the boards served
  them. A new parser starts from a real one.
- The PDF of November 2026 has a CANCELLED stamp its text layer lacks. Text
  extraction alone would publish that meeting.
- nyc.gov pages differ on every request (an analytics script), so a page is
  compared by what is read from it, and only a linked document by its bytes.
- A list of events cut at fifty is read to the end of its last whole month, and
  starts on the first of this one. The reconciler doubts a held meeting that a
  posted month lacks, so a month read in part would put real meetings in doubt.
- State must come out byte for byte the same when nothing changed: anything
  volatile in it, such as an error's text, makes every run commit and deploy.
- Google Calendars are read with `GOOGLE_API_KEY`, a repository secret, so only a
  run on GitHub can read them. An event that repeats may never end, so nothing
  past `meeting.MonthsAhead` is read.
- Google deletes an event whose status is `cancelled`. The title carries it.
- A meeting's ID is what subscribers' calendars know it by. Changing how IDs
  are made gives every subscriber every meeting twice.
- `tool/internal/publish/citymap` is the map. `make.py` makes `city.json`,
  `boards.json` and `streets/` from public files its docstring names; do not
  edit those by hand. `found.json` is kept by hand: how each board posts its
  calendar and where, as seen in December 2026.
- `core.js` is the map's logic and has tests:
  `node --test tool/internal/publish/citymap/core_test.mjs`. `map.js` draws,
  on three canvases: water, land and what moves over them. The land is drawn
  again only when what `draw` puts in its key changes, so anything new that
  shows there has to go in the key.
- The lettering font's license reserves its name, so the cut-down copy has
  another one.
- `data/site.sum` is what lets a change of design deploy. Nothing on a page may
  depend on the hour, or every run would deploy.
- The release of the program is named by the git hash of `tool/`. Nothing it
  needs to run can live outside that folder but `boards/` and `data/`.
