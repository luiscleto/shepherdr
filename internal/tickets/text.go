package tickets

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	maxTitle      = 120 // characters
	maxLabel      = 60  // characters
	maxText       = 8 << 10
	minOptions    = 2
	maxOptions    = 5
	maxFiles      = 20
	maxWatchers   = 20
	maxUnanswered = 20
	maxUnfinished = 50 // tasks one terminal created
	maxWaits      = 20 // tickets one task waits on
	maxShow       = 20 // tickets in one show
	// maxSize is how large agents can make a ticket with its trail, as it is
	// kept on disk. What the person and Shepherdr add is never refused for it.
	maxSize = 512 << 10
)

// Reason is why a request was refused.
type Reason string

const (
	Invalid    Reason = "invalid"
	NotFound   Reason = "not_found"
	NotAllowed Reason = "not_allowed"
	// WrongState is an action the ticket's state doesn't have.
	WrongState Reason = "wrong_state"
	// AlreadyAnswered is a second answer: the first one stands.
	AlreadyAnswered Reason = "already_answered"
	// Stale is an answer to a question that has changed since it was shown.
	Stale Reason = "stale"
	// Differs is a text to send that isn't what would be typed now.
	Differs Reason = "differs"
	Full    Reason = "full"
)

// Refusal is a request that changed nothing, with why in plain words.
type Refusal struct {
	Reason Reason
	Text   string
	// names is who Text names, if it names a terminal.
	names *Who
}

func (r *Refusal) Error() string { return r.Text }

func refuse(reason Reason, format string, values ...any) error {
	return &Refusal{Reason: reason, Text: fmt.Sprintf(format, values...)}
}

func itoa(number int) string { return strconv.Itoa(number) }

// unseen reports a character that shows nothing itself: it turns the text
// around it, joins or marks letters, or is a filler that looks like a space.
// Two labels that differ only by one look the same. The two selectors that
// pick an emoji's or a plain symbol's look are allowed.
func unseen(r rune) bool {
	switch r {
	case '\ufe0e', '\ufe0f':
		return false
	case '\u2800', '\U00016fe4', '\U0001d159': // fillers Unicode counts as visible
		return true
	}
	return unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// hidden reports an unseen character that isn't kept. The two joiners are
// kept, because joined emoji and Persian and Indic spellings need them.
func hidden(r rune) bool { return unseen(r) && r != '\u200c' && r != '\u200d' }

// blank reports text that shows nothing.
func blank(value string) bool {
	return strings.TrimFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unseen(r) || unicode.Is(unicode.Variation_Selector, r)
	}) == ""
}

// sameLabel reports two labels a person can't be expected to tell apart: they
// differ only in case, spacing, joiners, or how Unicode writes the same
// letters. Unseen characters go first, as one between a letter and its accent
// would keep NFKC from joining them.
func sameLabel(a, b string) bool {
	plain := func(value string) string {
		value = strings.Map(func(r rune) rune {
			if unseen(r) || unicode.Is(unicode.Variation_Selector, r) {
				return -1
			}
			return r
		}, value)
		return strings.Join(strings.Fields(norm.NFKC.String(value)), " ")
	}
	return strings.EqualFold(plain(a), plain(b))
}

func breaksLine(r rune) bool { return r == '\u2028' || r == '\u2029' }

// checkLine accepts one line of plain text. It refuses rather than changes
// it, because an option is sent back exactly as it was shown.
func checkLine(what, value string, limit int) (string, error) {
	value = strings.TrimSpace(value)
	switch {
	case blank(value):
		return "", refuse(Invalid, "%s is empty", what)
	case !utf8.ValidString(value):
		return "", refuse(Invalid, "%s isn't valid UTF-8 text", what)
	case strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || breaksLine(r) || hidden(r) }):
		return "", refuse(Invalid, "%s must be one line without control or invisible characters", what)
	case utf8.RuneCountInString(value) > limit:
		return "", refuse(Invalid, "%s is longer than %d characters", what, limit)
	}
	return value, nil
}

// lineBreaks writes every way to start a line as a newline.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n")

// acts reports a character that could act on a terminal.
func acts(r rune) bool { return r != '\n' && r != '\t' && unicode.IsControl(r) }

// cleanText is an agent's text of any number of lines, without the characters
// that could act on a terminal, turn the text around or hide in it.
func cleanText(what, value string) (string, error) {
	value = lineBreaks.Replace(strings.ToValidUTF8(value, "\uFFFD"))
	value = strings.Map(func(r rune) rune {
		if acts(r) || hidden(r) {
			return -1
		}
		return r
	}, value)
	return checkText(what, strings.TrimSpace(value))
}

// personText is the person's text exactly as they typed it, without the
// control characters that could act on a terminal.
func personText(what, value string) (string, error) {
	value = strings.Map(func(r rune) rune {
		if acts(r) {
			return -1
		}
		return r
	}, value)
	return checkText(what, value)
}

func checkText(what, value string) (string, error) {
	if blank(value) {
		return "", nil
	}
	if len(value) > maxText {
		return "", refuse(Invalid, "%s is longer than 8 KiB", what)
	}
	return value, nil
}

// plainLine is a name from Herdr, or of a file, on one line, for showing.
func plainLine(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || breaksLine(r) {
			return ' '
		}
		if hidden(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(value, "\uFFFD"))
	return strings.Join(strings.Fields(value), " ")
}

// looksQuoted are characters that look like quotation marks and aren't in
// Unicode's own lists of them: primes and the like, then the ornaments.
const looksQuoted = "\u02ba\u02dd\u02ee\u02f5\u02f6\u05f4\u2033\u2036\u2057\u3003" +
	"\u275b\u275c\u275d\u275e\u275f\u2760\u276e\u276f\U0001f676\U0001f677\U0001f678"

func quotationMark(r rune) bool {
	return unicode.In(r, unicode.Quotation_Mark, unicode.Pi, unicode.Pf) || strings.ContainsRune(looksQuoted, r)
}

// quoted is one line an agent chose, such as a name or a title, in quotes it
// can't close itself, because every quotation mark in it becomes an
// apostrophe.
func quoted(line string) string {
	return `"` + strings.Map(func(r rune) rune {
		if quotationMark(r) {
			return '\''
		}
		return r
	}, line) + `"`
}

// escaped is quoted as Go writes a string, so that what can't be seen shows as
// a code. Other marks that could pass for the closing one become apostrophes,
// because Go leaves them as they are.
func escaped(line string) string {
	return strconv.Quote(strings.Map(func(r rune) rune {
		if r != '"' && quotationMark(r) {
			return '\''
		}
		return r
	}, line))
}

// distinct is the tickets one show is for, each once.
func distinct(numbers []int) ([]int, error) {
	seen := map[int]bool{}
	var list []int
	for _, number := range numbers {
		if seen[number] {
			continue
		}
		if len(list) == maxShow {
			return nil, refuse(Invalid, "show takes at most %d tickets at once", maxShow)
		}
		seen[number] = true
		list = append(list, number)
	}
	return list, nil
}

// Question is what a ticket asks. Nil fields keep what an existing ticket
// has; a new question needs a title, and options or Review. A task is a title
// and a body.
type Question struct {
	Title *string `json:"title,omitempty"`
	Body  *string `json:"body,omitempty"`
	// Project is the name of one of the space's projects, for a new ticket only.
	Project *string  `json:"project,omitempty"`
	Options []string `json:"options,omitempty"`
	Review  bool     `json:"review,omitempty"`
}

// Check returns the question as it will be kept, or why it can't be.
func (q Question) Check() (Question, error) {
	var err error
	line := func(what string, value *string, limit int) *string {
		if value == nil || err != nil {
			return value
		}
		var checked string
		checked, err = checkLine(what, *value, limit)
		return &checked
	}
	q.Title = line("the title", q.Title, maxTitle)
	q.Project = line("the project", q.Project, maxProjectName)
	if err != nil {
		return q, err
	}
	if q.Body != nil {
		body, err := cleanText("the body", *q.Body)
		if err != nil {
			return q, err
		}
		q.Body = &body
	}
	if q.Review && len(q.Options) > 0 {
		return q, refuse(Invalid, "ask for a review or give options, not both")
	}
	if len(q.Options) == 0 {
		q.Options = nil
		return q, nil
	}
	if len(q.Options) < minOptions || len(q.Options) > maxOptions {
		return q, refuse(Invalid, "a decision needs %d to %d options", minOptions, maxOptions)
	}
	options := make([]string, 0, len(q.Options))
	for _, option := range q.Options {
		checked, err := checkLine("an option", option, maxLabel)
		if err != nil {
			return q, err
		}
		if slices.ContainsFunc(options, func(other string) bool { return sameLabel(other, checked) }) {
			return q, refuse(Invalid, "two options are the same or look the same")
		}
		options = append(options, checked)
	}
	q.Options = options
	return q, nil
}
