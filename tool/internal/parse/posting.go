package parse

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"cbcal/internal/meeting"
)

// posting is one entry of a board's calendar as the board words it. Title and
// about may hold HTML. Location and address are given only where the calendar
// has them apart from the text.
type posting struct {
	url, title, about string
	date              meeting.Date
	start, end        string
	problem           string
	location, address string
	cancelled         bool
	tentative         bool
}

const online = "Online"

var (
	inline    = regexp.MustCompile(`(?i)</?(?:a|b|em|font|i|span|strong|sup|u)\b[^>]*>`)
	off       = regexp.MustCompile(`(?i)\b(cancell?ed|postponed)\b`)
	offFirst  = regexp.MustCompile(`(?i)^\W*(?:this meeting (?:is|has been) )?(cancell?ed|postponed)\b`)
	standing  = regexp.MustCompile(`(?i)^\W*(?:meeting )?(?:cancell?ed|postponed)\W*|\W+(?:cancell?ed|postponed)\W*$`)
	telling   = regexp.MustCompile(`(?i)\b(amended|hearings?|joint|new date|only|rescheduled|session|tbd)\b`)
	undecided = regexp.MustCompile(`(?i)\b(tba|tbd|to be (?:announced|determined))\b`)
	remote    = regexp.MustCompile(`(?i)\bvirtual(ly)? only\b|\bvirtual meeting only\b|\bzoom only\b|\bno in[- ]person\b|\b(completely|entirely|fully) (remote|virtual)\b`)
	present   = regexp.MustCompile(`(?i)\bin[- ]person\b`)
	joining   = regexp.MustCompile(`(?i)\b(webex\.com|zoom\.us|zoomgov\.com|teams\.microsoft\.com)/|\bvia (?:webex|zoom)\b`)
	addressed = regexp.MustCompile(`^(?:(.*?),\s*)?(\d[\w-]* .+,? NY(?: \d{5})?)$`)
)

// plain is the text of a piece of HTML. A tag within a word leaves it whole.
func plain(s string) string {
	return strip(tag.ReplaceAllString(inline.ReplaceAllString(s, ""), " "))
}

// observe reads a posting, unless it names no body of the board.
func (p posting) observe(board meeting.Board) (o meeting.Observation, ok bool) {
	title, about := plain(p.title), plain(p.about)
	bodies := board.Named(title)
	if len(bodies) == 0 {
		return o, false
	}
	body := bodies[0]
	o = meeting.Observation{
		URL: p.url, Body: body.ID, Date: p.date, Month: p.date.Month(), Start: p.start, End: p.end,
		Location: p.location, Address: p.address, Problem: p.problem, Status: meeting.Confirmed,
	}
	if body.Name == "" {
		o.Title = standing.ReplaceAllString(title, "")
	}
	switch {
	case remote.MatchString(title), o.Location == "" && remote.MatchString(about):
		o.Location, o.Address = online, ""
	case o.Location == "":
		if at, found := board.Find(title + " " + about); found {
			o.Location, o.Address = at.Name, at.Address
		}
	}
	var notes []string
	if o.Location == "" && !present.MatchString(about) && !undecided.MatchString(about) && joining.MatchString(p.about) {
		o.Location = online
		notes = append(notes, "The board posted a link to join and no room")
	}

	if p.tentative {
		o.Status = meeting.Tentative
	}
	said := off.FindString(title)
	if first := offFirst.FindStringSubmatch(about); said == "" && first != nil {
		said = first[1]
	}
	if said != "" || p.cancelled {
		o.Status = meeting.Cancelled
		if strings.EqualFold(said, "postponed") {
			notes = append(notes, "Postponed by the board")
		}
	}
	if o.Title == "" && !strings.EqualFold(title, body.Name) && (len(bodies) > 1 || adds(title, body.Name)) {
		notes = append(notes, fmt.Sprintf("Posted as “%s”", title))
	}
	o.Note = strings.Join(notes, ". ")
	return o, true
}

// adds reports whether a posted title tells more than the name of its body.
func adds(title, name string) bool {
	return slices.ContainsFunc(telling.FindAllString(title, -1), func(word string) bool {
		return !strings.Contains(strings.ToLower(name), strings.TrimSuffix(strings.ToLower(word), "s"))
	})
}

// printed gives the name and address of a place written on one line. One not
// yet decided is neither.
func printed(board meeting.Board, text string) (name, address string) {
	if undecided.MatchString(text) {
		return "", ""
	}
	if name, address = board.Locate(text); address != "" {
		return name, address
	}
	if m := addressed.FindStringSubmatch(text); m != nil {
		if m[1] == "" {
			street, _, _ := strings.Cut(m[2], ",")
			return street, m[2]
		}
		return m[1], m[2]
	}
	return name, ""
}

// since is the first day of the month before a document was read. A calendar
// that keeps its past is read from there.
func since(board meeting.Board, d Document) (meeting.Date, *time.Location, error) {
	zone, err := time.LoadLocation(board.Timezone)
	if err != nil {
		return "", nil, err
	}
	now := d.Fetched.In(zone)
	return meeting.DateOf(time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, zone)), zone, nil
}

func strip(s string) string { return strings.Join(strings.Fields(html.UnescapeString(s)), " ") }
