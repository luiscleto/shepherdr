package shares_test

import (
	"bytes"
	"fmt"
	. "github.com/luiscleto/shepherdr/internal/oracle"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func TestRecordQuote(t *testing.T) {
	table := Create(t, "rules/quote.tsv", "how", "input", "output")
	for _, value := range strs {
		table.Row("%q", value, fmt.Sprintf("%q", value))
		var out bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == "v" {
				return attr
			}
			return slog.Attr{}
		}}))
		logger.Info("", "v", value)
		table.Row("log value", value, strings.TrimSuffix(strings.TrimPrefix(out.String(), "v="), "\n"))
		table.Row("query", value, url.QueryEscape(value))
	}
	for _, value := range []string{"a=b", "a b", "a'b", "a,b", "[a]", "key", "~-_.!*()", "+", "%", "w1:p1", "/tmp/a", "é=1"} {
		table.Row("query", value, url.QueryEscape(value))
		var out bytes.Buffer
		slog.New(slog.NewTextHandler(&out, nil)).Info("", "v", value)
		table.Row("log value", value, strings.TrimSuffix(out.String()[strings.Index(out.String(), " v=")+3:], "\n"))
	}
}

func TestRecordStrings(t *testing.T) {
	table := Create(t, "rules/strings.tsv", "function", "input", "output")
	inputs := append([]string{
		"ABC", "İI", "ıi", "ΑΣ", "ẞß", "K\u212a", "ſS", "ǅ", "Ⅷ", "Ⓐ", "\U00010400", "ᲀ", "Ꭰꭰ", "\u1c89", "\ua7cb", "\ua7ce", "\ua7d2",
		" a  b ", "\t a\nb \r", "\u0085a\u0085", "\u00a0a\u00a0b", "\u1680a\u180eb", "\u2000a\u200ab", "\u200ba\u200b", "\u202fa\u205fb\u3000", "\ufeffa", "a\x1cb\x1f", "a\x0bb\x0cc", "\x85a", "\xa0a",
	}, strs...)
	for _, value := range inputs {
		table.Row("lower", value, strings.ToLower(value))
		table.Row("upper", value, strings.ToUpper(value))
		table.Row("trim", value, strings.TrimSpace(value))
		table.Row("fields joined with |", value, strings.Join(strings.Fields(value), "|"))
		table.Row("valid", value, strconv.FormatBool(utf8.ValidString(value)))
		table.Row("repair", value, strings.ToValidUTF8(value, "\ufffd"))
		table.Row("repair each byte", value, string([]rune(value)))
		table.Row("characters", value, strconv.Itoa(utf8.RuneCountInString(value)))
		table.Row("padded to 6", value, fmt.Sprintf("%-*s|", 6, value))
	}
	equal := Create(t, "rules/equal-fold.tsv", "a", "b", "same")
	for _, pair := range [][2]string{{"a", "A"}, {"k", "\u212a"}, {"K", "\u212a"}, {"s", "ſ"}, {"ß", "ss"}, {"ß", "ẞ"}, {"σ", "ς"}, {"Σ", "ς"}, {"i", "İ"}, {"ı", "I"}, {"ı", "i"}, {"µ", "μ"}, {"µ", "Μ"},
		{"å", "\u212b"}, {"ǆ", "ǅ"}, {"Ω", "\u2126"}, {"é", "e\u0301"}, {"\xff", "\ufffd"}, {"\xff", "\xfe"}, {"\xff", "\xff"}, {"", ""}, {"a", ""}, {"a", "ab"}, {"Ꭰ", "ꭰ"}, {"\u1c80", "В"}, {"ﬀ", "ff"}, {"\ua7cf", "\ua7ce"}} {
		equal.Row(pair[0], pair[1], strconv.FormatBool(strings.EqualFold(pair[0], pair[1])))
	}
}

func TestRecordNormal(t *testing.T) {
	table := Create(t, "rules/normalise.tsv", "input", "nfkc", "nfkd")
	marks := func(count int) string { return strings.Repeat("\u0301", count) }
	for _, value := range append([]string{
		"é", "e\u0301", "e\u0301\u0327", "e\u0327\u0301", "\u1e9b\u0323", "ﬁ", "Å\u212b", "①②", "½", "ﾊﾟ", "ガ", "カ\u3099", "가", "각", "\u1100\u1161", "\u1100\u1161\u11a8", "가\u11a8", "\u1100\u1161\u11a7", "각\u11a8",
		"ϲ", "ℋ", "𝐀", "㌀", "㍿", "\ufdfa", "\u0344", "\u0958", "\u2adc", "\U0001d15e", "\ufb1d", "\u0f73", "\u0f71\u0f72\u0f74", "\u0301a", "\u0327\u0301", "a\u0315\u0300\u05ae\u0300\u0301b", "\u1100\u0300\u1161",
		"\u00a0", "\u2003", "\u3000", "\u2024\u2025\u2026", "\u00a8", "\u037e", "\u1fee", "\u0340\u0341\u0343", "\u0387", "\u2126", "\uf900", "\U0002f800", "\u200d", "\u034f", "\ufe0f",
		"\U00016d63\U00016d67\U00016d67", "\U00016d68", "\U000105d2\u0307", "\U000105c9", "\U000113c5", "\U0001611e\U0001611e", "\U0001ccd6", "\ua7f1", "\U00010ec5",
		"a\xffé", "e\xff\u0301", "\xe2\x82e\u0301",
		// More than 30 marks in a row get a joiner between them.
		"a" + marks(29), "a" + marks(30), "a" + marks(31), "a" + marks(32), "a" + marks(61), "a" + marks(62), marks(30), marks(31), marks(32), "é" + marks(29), "é" + marks(30), "a" + strings.Repeat("\u0344", 15), "a" + strings.Repeat("\u0344", 16), "가" + marks(31), "a" + marks(30) + "\u200d" + marks(30),
	}, strs...) {
		table.Row(value, norm.NFKC.String(value), norm.NFKD.String(value))
	}
}

// Go's own Unicode tables, for core/ to be generated from.
func TestRecordUnicode(t *testing.T) {
	table := Create(t, "rules/unicode.tsv", "table", "from", "to", "value")
	hex := func(r rune) string { return fmt.Sprintf("%04X", r) }
	table.Row("version", "", "", unicode.Version)
	table.Row("normal version", "", "", norm.Version)
	sets := []struct {
		name string
		has  func(rune) bool
	}{
		{"Cc", unicode.IsControl}, {"Cf", in(unicode.Cf)}, {"Mn", in(unicode.Mn)}, {"Pi", in(unicode.Pi)}, {"Pf", in(unicode.Pf)}, {"Ps", in(unicode.Ps)}, {"N", in(unicode.N)}, {"L", unicode.IsLetter}, {"Nd", unicode.IsDigit},
		{"White_Space", unicode.IsSpace}, {"Other_Default_Ignorable_Code_Point", in(unicode.Other_Default_Ignorable_Code_Point)}, {"Variation_Selector", in(unicode.Variation_Selector)},
		{"Quotation_Mark", in(unicode.Quotation_Mark)}, {"IsPrint", unicode.IsPrint},
	}
	for _, set := range sets {
		start := rune(-1)
		for r := rune(0); r <= unicode.MaxRune+1; r++ {
			has := r <= unicode.MaxRune && set.has(r)
			if has && start < 0 {
				start = r
			}
			if !has && start >= 0 {
				table.Row(set.name, hex(start), hex(r-1), "")
				start = -1
			}
		}
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if strconv.IsPrint(r) != unicode.IsPrint(r) {
			t.Fatalf("%U prints for only one of %%q and IsPrint", r)
		}
		if r >= 0xd800 && r < 0xe000 {
			continue
		}
		if lower := unicode.ToLower(r); lower != r {
			table.Row("lower", hex(r), hex(r), hex(lower))
		}
		if upper := unicode.ToUpper(r); upper != r {
			table.Row("upper", hex(r), hex(r), hex(upper))
		}
		// Following fold from a character leads through all that EqualFold takes
		// as the same, and back.
		if next := unicode.SimpleFold(r); next != r {
			table.Row("fold", hex(r), hex(r), hex(next))
		}
	}
	list := func(value string) string {
		var parts []string
		for _, r := range value {
			parts = append(parts, hex(r))
		}
		return strings.Join(parts, " ")
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xd800 && r < 0xe000 {
			continue
		}
		one := string(r)
		if class := norm.NFKD.PropertiesString(one).CCC(); class != 0 {
			table.Row("ccc", hex(r), hex(r), strconv.Itoa(int(class)))
		}
		if r >= 0xac00 && r <= 0xd7a3 {
			continue // Hangul follows from the rule, not from a table
		}
		if full := norm.NFKD.String(one); full != one {
			table.Row("nfkd", hex(r), hex(r), list(full))
		}
		// The pair that NFC joins to this character, if there is one.
		parts := []rune(norm.NFD.String(one))
		if norm.NFC.String(one) != one || len(parts) < 2 {
			continue
		}
		last := parts[len(parts)-1]
		first := []rune(norm.NFC.String(string(parts[:len(parts)-1])))
		if len(first) != 1 || norm.NFC.String(string(first[0])+string(last)) != one {
			t.Fatalf("%U has no pair", r)
		}
		table.Row("compose", hex(first[0]), hex(last), hex(r))
	}
}

func in(table *unicode.RangeTable) func(rune) bool {
	return func(r rune) bool { return unicode.Is(table, r) }
}

func TestRecordTimes(t *testing.T) {
	table := Create(t, "rules/times.tsv", "how", "input", "output", "error")
	for _, input := range []string{
		"2026-12-25T10:00:00Z", "2026-12-25T10:00:00.1Z", "2026-12-25T10:00:00.120Z", "2026-12-25T10:00:00.000Z", "2026-12-25T10:00:00.123456789Z", "2026-12-25T10:00:00.1234567891Z", "2026-12-25T10:00:00.000000001Z", "2026-12-25T10:00:00,5Z", "2026-12-25T10:00:00.Z",
		"2026-12-25T10:00:00+01:00", "2026-12-25T10:00:00-00:00", "2026-12-25T10:00:00+00:00", "2026-12-25T10:00:00+23:59", "2026-12-25T10:00:00+24:00", "2026-12-25T10:00:00+05:30:15", "2026-12-25T10:00:00+0100", "2026-12-25T10:00:00+1:00", "2026-12-25T10:00:00+01:60",
		"2026-12-25t10:00:00z", "2026-12-25T10:00:00z", "2026-12-25 10:00:00Z", "2026-12-25T10:00:00", "2026-12-25T10:00Z", "2026-12-25", "", " 2026-12-25T10:00:00Z", "2026-12-25T10:00:00Z ", "2026-12-25T10:00:00ZZ",
		"2026-12-25T1:00:00Z", "2026-12-25T24:00:00Z", "2026-12-25T23:59:60Z", "2026-12-25T23:60:00Z", "2026-13-01T00:00:00Z", "2026-00-01T00:00:00Z", "2026-02-29T00:00:00Z", "2028-02-29T00:00:00Z", "2100-02-29T00:00:00Z", "2000-02-29T00:00:00Z", "2026-04-31T00:00:00Z", "2026-01-00T00:00:00Z",
		"0001-01-01T00:00:00Z", "0000-01-01T00:00:00Z", "9999-12-31T23:59:59.999999999Z", "10000-01-01T00:00:00Z", "-001-01-01T00:00:00Z", "1969-12-31T23:59:59.9Z", "0001-01-01T00:00:00+01:00", "9999-12-31T23:59:59-01:00",
	} {
		var at time.Time
		err := at.UnmarshalJSON([]byte(`"` + input + `"`))
		output := ""
		if err == nil {
			_, offset := at.Zone()
			output = fmt.Sprintf("%d s %d ns, offset %d s", at.Unix(), at.Nanosecond(), offset)
			data, err := at.MarshalJSON()
			table.Row("write JSON", input, string(data), Failed(err))
			data, err = at.UTC().Truncate(time.Millisecond).MarshalJSON()
			table.Row("write JSON, UTC, cut to ms", input, string(data), Failed(err))
			table.Row("RFC 3339 without fraction", input, at.Format(time.RFC3339), "")
			table.Row("HTTP date", input, at.UTC().Format(http.TimeFormat), "")
		}
		table.Row("read JSON", input, output, Failed(err))
	}
	for _, at := range []time.Time{time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("", 24*3600)), time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("", 3601))} {
		data, err := at.MarshalJSON()
		_, offset := at.Zone()
		table.Row("write JSON, year and offset in s", fmt.Sprintf("%d %d", at.Year(), offset), string(data), Failed(err))
	}
	for _, name := range []string{"UTC", "Europe/Lisbon", "America/New_York", "Asia/Kolkata", "Australia/Lord_Howe", "Pacific/Apia"} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		// Around both changes of the clocks in 2026, and in 2050, past most tables.
		for _, input := range []string{"2026-01-15T12:00:00.999Z", "2026-03-08T06:59:59Z", "2026-03-08T07:00:00Z", "2026-03-29T00:59:59Z", "2026-03-29T01:00:00Z", "2026-04-04T14:59:59Z", "2026-04-04T15:00:00Z", "2026-10-03T15:30:00Z", "2026-10-25T01:00:00Z", "2026-11-01T06:00:00Z", "2050-07-01T00:00:00Z", "1900-01-01T00:00:00Z"} {
			at, err := time.Parse(time.RFC3339, input)
			if err != nil {
				t.Fatal(err)
			}
			table.Row("ticket clock in "+name, input, at.In(zone).Format("2006-01-02 15:04:05"), "")
			table.Row("RFC 3339 in "+name, input, at.In(zone).Format(time.RFC3339), "")
		}
	}
	for _, input := range []string{"30s", "2m", "1h30m", "1.5h", "0", "+5s", "-5s", "1", "", "s", ".s", ".5s", "1.s", "1ms", "1us", "1µs", "1μs", "1ns", "1d", "1 s", "1s ", "1S", "9223372036854775807ns", "9223372036854775808ns", "-9223372036854775808ns", "2562047h47m16.854775807s", "2562048h", "0.000000000000000001h", "1h1h"} {
		duration, err := time.ParseDuration(input)
		output := ""
		if err == nil {
			output = fmt.Sprintf("%d ns, written %s", int64(duration), duration)
		}
		table.Row("duration", input, output, Failed(err))
	}
}
