# cbcal

Reads community boards' meeting calendars, in whatever form each board posts
them, and publishes them as feeds people can subscribe to. GitHub Actions runs
it; nothing else has to stay up.

Forty-six of the city's 59 boards are covered: Bronx 1 to 11, Brooklyn 1, 4, 6, 7,
9, 10, 11, 13, 14, 15, 16, 17 and 18, Manhattan 1, 2, 3, 4, 6, 8, 10 and 12,
Queens 1, 3, 4, 5, 7, 8, 9, 10, 11, 12 and 14, and Staten Island 1 to 3.

## How it works

```
boards/<id>.json   what to read, how to read it, where to publish
      │
  sources ──► parsers ──► reconcile ──► data/<id>.json ──► publishers
```

| Parser | Reads |
|---|---|
| `html-datelist` | a page that names a meeting a line, its date first |
| `claude-document` | a PDF or a picture, looked at by a model |
| `ics` | an iCalendar feed |
| `tribe` | The Events Calendar for WordPress: `/wp-json/tribe/events/v1/events?per_page=50&start_date=first+day+of+this+month` |
| `nyc-calevents` | the `calendar-events.js` script behind some nyc.gov calendars |
| `pattern` | nothing: projects each body's usual day, as tentative |

| Publisher | Gives |
|---|---|
| `ics` | `<id>.ics`, to subscribe to from Apple Calendar or Outlook |
| `google` | a public Google Calendar, written through its API |
| `site` | `<id>.html`, with schema.org events |
| `atom` | `<id>.atom`, an entry for each meeting posted, moved or cancelled |
| `json` | `<id>.json` |

`index.html` is a map of all 59 boards. The ones with a file in `boards/` and
`site` among their publishers are filled in with their streets and meetings;
the rest are sketched, with a link to the board's own site. Four carry a
warning, written in `core.js`. Manhattan 5 and 11, whose calendars programs are
kept from reading, are taped off, with the sections of the Open Meetings Law on
public notice. Bronx 12 and Brooklyn 12, whose calendar pages have no dates, are
medical emergencies. A board loses its warning when it is covered.

What the reconciler holds to:

- Sources are trusted in the order the board file lists them. The first to
  give a day, a time or a place is believed; a different day from another is
  shown as a problem.
- A cancellation is believed from any source, dated or not.
- A meeting that vanishes is marked tentative, never cancelled.
- A source that cannot be read keeps its last reading. A site that does not
  answer is only called failing once a whole day has passed without one.
- A meeting keeps its ID when it moves within its month, and when a projection
  becomes a posted meeting.

## Running it here

```sh
cd tool && go test ./internal/parse          # one package
cd tool && go build -o ../cbcal ./cmd/cbcal && cd .. && ./cbcal
```

It writes `data/` and `site/`. PDFs are read through
Claude Code with the sign-in it has, or through the Claude API when
`ANTHROPIC_API_KEY` is set. Without either the PDFs are listed as failing and
the rest is published.

## The workflows

`sync.yml` runs hourly, when a board file changes, and by hand. A run that
finds nothing new is one job that downloads the program and uses no action.
The program is a static binary released under the git hash of `tool/`, so the
one downloaded is always the one checked in; if it is missing the job builds it.

The first run of each day records the day, which shows on the page and moves
the projections on. A failure turns the `alert` job red when it starts and once
a day while it lasts.

`tool.yml` tests a change, checks the workflows with actionlint and zizmor,
and releases the program with a provenance attestation.

GitHub delays and drops scheduled runs. Where that matters, have an outside
clock start `sync.yml` through `workflow_dispatch`.

## Setting it up

The repository has to be public for free Pages and runners. In its settings,
set **Pages → Source** to **GitHub Actions**, and turn on immutable releases.
Everything below is optional.

### Claude, to read PDFs

With a Claude subscription, make a token and store it as a secret:

```sh
claude setup-token
gh secret set CLAUDE_CODE_OAUTH_TOKEN
```

The job then installs Claude Code, on runs that have a new document to read,
and gives it the document with no tools. The token lasts a year.

With a Claude Console account instead, nothing has to be stored. Add
`https://token.actions.githubusercontent.com` as a
federation issuer, and a rule for a service account with the audience
`https://api.anthropic.com` that matches these claims:

| Claim | Value |
|---|---|
| `repository_id` | `gh api repos/OWNER/REPO --jq .id` |
| `workflow_ref` | `OWNER/REPO/.github/workflows/sync.yml@refs/heads/main` |

Set the repository variables `ANTHROPIC_FEDERATION_RULE_ID`,
`ANTHROPIC_ORGANIZATION_ID` and, if the rule covers several workspaces,
`ANTHROPIC_WORKSPACE_ID`. An `ANTHROPIC_API_KEY` secret works
too. Either is used ahead of the subscription.

The model is Claude Opus 5.6, which keeps requests for 30 days. Through the
API, a request it declines is retried on another model.

### A Google API key, to read Google Calendars

Nine boards keep theirs on Google Calendar, which answers programs only through
its API. In a Google Cloud project, enable the Google Calendar API, make an API
key restricted to it, and store the key:

```sh
gh secret set GOOGLE_API_KEY
```

### Google Calendar, to publish to it

```sh
gcloud services enable calendar-json.googleapis.com iamcredentials.googleapis.com sts.googleapis.com
gcloud iam service-accounts create cbcal
gcloud iam workload-identity-pools create github --location=global
gcloud iam workload-identity-pools providers create-oidc github \
  --location=global --workload-identity-pool=github \
  --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping=google.subject=assertion.sub,attribute.repository_id=assertion.repository_id \
  --attribute-condition="assertion.repository_id == 'REPO_ID' && assertion.ref == 'refs/heads/main'"
gcloud iam service-accounts add-iam-policy-binding cbcal@PROJECT.iam.gserviceaccount.com \
  --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/github/attribute.repository_id/REPO_ID"
```

Make a calendar for the board in Google Calendar, make it public, and share it
with the service account with **Make changes to events**. Put its ID in the
board file as `google_calendar`. Set the repository variables
`GOOGLE_SERVICE_ACCOUNT` to the account's address and
`GOOGLE_WORKLOAD_PROVIDER` to
`projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/github/providers/github`.

## Adding a board

Copy `boards/bronx-4.json`. The board's `id` has to be the one the map has for
it, such as `queens-7` or `staten-island-2`.

- `bodies` are its committees, each with the lower-case words that name it in a
  source and, if it has one, its usual day (`"2 monday"`, `"last friday"`) and
  usual `place`.
- `places` are where it meets, each with its full address, the lower-case words
  that name it in a source, and `at`, its longitude and latitude. A printed
  place that says more than the file knows keeps its own words, and one with
  another street number gets no address.
- `sources` are what to read: an address, or with `from` and `link` the newest
  documents another source links to. `page` is where to send people when the
  address holds only the data behind a page.

For a board on The Events Calendar, copy `boards/manhattan-4.json` instead, and
for an nyc.gov calendar drawn from a script, `boards/bronx-2.json`.
For a Google Calendar, copy `boards/brooklyn-2.json`: the calendar's ID is the
`src` of the calendar on the board's page, in base64 if it has no `@`, and goes
in the address with its `@` written `%40`. One calendar for each committee, as
in `boards/queens-2.json`, is a source each.
For a page of text, copy `boards/queens-1.json` where a heading stands over the
days (`html-headings`), `boards/brooklyn-16.json` where each day stands over its
meeting (`html-entries`), and `boards/queens-11.json` where the page lists the
days of the full board alone (`html-dates`).
For a page that only links to its PDFs, copy `boards/bronx-10.json`: its first
source has the parser `links`, and `link` matches the words of a link or its
address. Claude reads each new PDF once.
There a body with no `name`, listed last, takes in what no other body matches
and shows it under the title it was posted with; `ignore` lists what to leave
out, such as days the office is closed. A meeting several bodies hold goes under
the first one listed, with the posted title beside it.

nyc.gov refuses the names HTTP libraries go by and answers a program that says
what it is. The program keeps to each site's `robots.txt`, the wait it asks for
between requests included. Leave out a board whose site refuses programs, and
ask the board.

## Boards still to add

As seen in December 2026, the easiest first. `found.json`, beside the map, has
the address for each.

| Boards | They post | What it takes |
|---|---|---|
| Manhattan 11 | an Airtable, whose `robots.txt` bars programs from shared tables | asking the board for a feed |
| Bronx 12 | no dates | asking the board |
| Brooklyn 12 | its next meetings, on its home page only | a parser for that page |
| Manhattan 5 | a site behind Cloudflare's browser check, which turns every program away | asking the board to let the calendar through |
