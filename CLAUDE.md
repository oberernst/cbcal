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
- State must come out byte for byte the same when nothing changed: anything
  volatile in it, such as an error's text, makes every run commit and deploy.
- Google deletes an event whose status is `cancelled`. The title carries it.
- A meeting's ID is what subscribers' calendars know it by. Changing how IDs
  are made gives every subscriber every meeting twice.
- The release of the program is named by the git hash of `tool/`. Nothing it
  needs to run can live outside that folder but `boards/` and `data/`.
