package tickets

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
	"github.com/luiscleto/shepherdr/internal/shares"
)

var hostile = []string{
	"", " ", "plain", "  two  words ", "a\nb", "a\r\nb\rc\u2028d\u2029e", "\n\n a \n\n", "a\tb", "a\x00b", "a\x1b[31mb", "a\x7fb", "a\u0085b", "a\u009bb", "a\u00a0b",
	"a\u200bb", "a\u200cb", "a\u200db", "a\u2060b", "a\ufeffb", "a\u202eb", "a\u2066b\u2069", "a\u00adb", "a\u034fb", "a\u115fb", "a\u3164b", "a\uffa0b", "a\u180eb", "a\u180bb", "a\u061cb", "a\U000e0041b", "a\U000e0100b", "a\u2065b",
	"\u2800", "a\u2800b", "\U00016fe4", "\U0001d159", "\u200d", "\ufe0f", "\ufe0e", "\u00a0\u3000", "☎\ufe0e", "❤\ufe0f", "👩\u200d💻", "نامه\u200cای",
	"a\xffb", "a\xff\xfeb", "\xff", "\xe2\x82", "say \"hi\"", "“q” ‘q’ «q» „q‟ ‹q›", "\u02ba\u02dd\u02ee\u02f5\u02f6\u05f4\u2033\u2036\u2057\u3003", "\u275b\u275c\u275d\u275e\u275f\u2760\u276e\u276f\U0001f676\U0001f677\U0001f678", "「q」『q』〝q〞〟", "＂q＇", "a\\b", "it's",
	"é", "e\u0301", "<&>", "A · B", strings.Repeat("x", 60), strings.Repeat("x", 61), strings.Repeat("é", 60), strings.Repeat("😀", 61), strings.Repeat("\ufdfa", 60),
}

func TestRecordRules(t *testing.T) {
	table := oracle.Create(t, "rules/ticket-text.tsv", "function", "input", "output", "refusal")
	for _, value := range hostile {
		got, err := checkLine("a label", value, maxLabel)
		table.Row("line, 60 characters", value, got, oracle.Failed(err))
		got, err = cleanText("the body", value)
		table.Row("agent text", value, got, oracle.Failed(err))
		got, err = personText("the note", value)
		table.Row("person text", value, got, oracle.Failed(err))
		table.Row("shown line", value, plainLine(value), "")
		table.Row("quoted", value, quoted(value), "")
		table.Row("escaped", value, escaped(value), "")
		table.Row("blank", value, strconv.FormatBool(blank(value)), "")
	}
	// Long texts are written as counts: the limit is in bytes, after cleaning.
	for _, each := range []struct {
		part  string
		count int
	}{{"x", maxText}, {"x", maxText + 1}, {"é", maxText / 2}, {"é", maxText/2 + 1}, {"\u200b", maxText + 1}, {"\r\n", maxText}, {"\xff", maxText + 1}, {" ", maxText + 1}} {
		for _, rule := range []struct {
			name  string
			apply func(string, string) (string, error)
		}{{"agent text", cleanText}, {"person text", personText}} {
			got, err := rule.apply("the body", "a"+strings.Repeat(each.part, each.count-1))
			table.Row(rule.name+", length only", fmt.Sprintf("a then %s %d times", each.part, each.count-1), strconv.Itoa(len(got)), oracle.Failed(err))
		}
	}

	same := oracle.Create(t, "rules/same-label.tsv", "a", "b", "same")
	for _, pair := range [][2]string{{"Day", "day"}, {"Day", "D ay"}, {"a  b", "a b"}, {"a\u00a0b", "a b"}, {"a\u200db", "ab"}, {"é", "e\u0301"}, {"é", "e\u200d\u0301"}, {"ﬁ", "FI"}, {"①", "1"}, {"Ａ", "a"}, {"ß", "ss"}, {"ẞ", "ß"}, {"k", "\u212a"}, {"☎", "☎\ufe0e"}, {"❤", "❤\ufe0f"}, {"a", "а"}, {"İ", "i\u0307"}, {"İ", "i"}, {"σ", "ς"}, {"½", "1⁄2"}, {"½", "1/2"}, {"a\u2800b", "ab"}, {"ガ", "ｶﾞ"}, {"ſ", "S"}} {
		same.Row(pair[0], pair[1], strconv.FormatBool(sameLabel(pair[0], pair[1])))
	}

	own := oracle.Create(t, "rules/lookalikes.tsv", "name", "skeleton", "taken")
	names := append([]string{"No project", "no project", "NO  PROJECT", "Nо рrоjеct", "N0 pr0ject", "Nó prójéct", "No projects", "Noproject", "ΝΟ ΡRΟJΕϹΤ", "Ｎｏ ｐｒｏｊｅｃｔ", "𝐍𝐨 𝐩𝐫𝐨𝐣𝐞𝐜𝐭", "No\u200bproject", "No \u200bproject", "Ⲛⲟ project", "ＡＩＩ projects and spaces", "AII projects and spaces", "Al1 pr0jects and spaces", "Ꭺll projects and spaces", "C1osed spaces", "Follow itś space", "FoIlow its workspace", "Ƒollow its space", "ϝollow its space", "İ", "ı", "Ł", "ø"}, ownNames...)
	for letter := 'a'; letter <= 'z'; letter++ {
		if like := lookalikes[letter]; like != "" {
			names = append(names, like, strings.ToUpper(like))
		}
	}
	for _, name := range names {
		taken := ""
		for _, each := range ownNames {
			if looksLike(name, each) {
				taken = each
				break
			}
		}
		own.Row(name, skeleton(name), taken)
	}

	handles := oracle.Create(t, "rules/handles.tsv", "herdr", "pane", "terminal", "pid", "start", "agent", "key", "place", "handle")
	for _, source := range []shares.Source{
		{Herdr: "core", PaneID: "t1", TerminalID: "core-1:t1", PID: 100, Start: 7, Agent: "claude-code"},
		{Herdr: "core", PaneID: "t1", TerminalID: "core-1:t1", PID: 100, Start: 7},
		{Herdr: "core", PaneID: "t|1", TerminalID: `a"b\c`, PID: 1, Start: 18446744073709551615, Agent: "né\u200b\x00\xff\U0001fae8\U0001f6d8"},
		{Herdr: "tui", PaneID: "w1:p1", TerminalID: "term-1", PID: 100, Start: 7, Agent: "codex"}, {},
	} {
		handles.Row(source.Herdr, source.PaneID, source.TerminalID, strconv.Itoa(source.PID), strconv.FormatUint(uint64(source.Start), 10), source.Agent, terminalKey(source), place(source), Handle(source))
	}
}

// The 512 KiB limit counts the file as it is written. The file is not kept,
// only what it is made of, its length and its hash.
func TestRecordTicketSize(t *testing.T) {
	table := oracle.Create(t, "rules/ticket-size.tsv", "filler", "times", "bytes", "sha256", "refusal")
	at := time.Date(2026, 12, 25, 10, 0, 0, 120_000_000, time.UTC)
	who := terminalWho(shares.Source{Herdr: "core", PaneID: "t1", TerminalID: "core-1:t1", PID: 100, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"})
	apply := func(filler string, times int) ([]byte, error) {
		store, err := OpenStore(filepath.Join(t.TempDir(), "tickets"), quiet())
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		ticket := Ticket{Kind: Task, Title: "Size <limit>", State: Open, AskedBy: who, Revision: 1, Trail: []Entry{{At: at, Who: who, What: Created, To: Open}}}
		if _, err := store.create(ticket, nil); err != nil {
			t.Fatal(err)
		}
		next, err := store.changeLocked(1, maxSize, func(ticket *Ticket) error {
			ticket.Trail = append(ticket.Trail, Entry{At: at, Who: who, What: Commented, Text: "@" + strings.Repeat(filler, times)})
			return nil
		})
		if err != nil {
			return nil, err
		}
		want, err := encode(next)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(store.dir, "1.json"))
		if err != nil || !bytes.Equal(data, want) {
			t.Fatalf("the file isn't the encoded ticket: %v", err)
		}
		return data, nil
	}
	base, err := apply("", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("ORACLE_OUT"), "rules/ticket-size.json"), base, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, filler := range []string{"x", "<", "&", "\"", "\\", "\n", "\t", "\x01", "\x08", "\x7f", "é", "\u2028", "😀", "\xff"} {
		one, err := apply(filler, 1)
		if err != nil {
			t.Fatal(err)
		}
		most := (maxSize - len(base)) / (len(one) - len(base))
		for _, times := range []int{1, most, most + 1} {
			data, err := apply(filler, times)
			if err != nil {
				table.Row(filler, strconv.Itoa(times), "", "", err.Error())
				continue
			}
			sum := sha256.Sum256(data)
			table.Row(filler, strconv.Itoa(times), strconv.Itoa(len(data)), hex.EncodeToString(sum[:]), "")
		}
	}
	// Full says there may be no room left for another question.
	full := oracle.Create(t, "rules/ticket-full.tsv", "bytes", "full")
	for _, extra := range []int{-1, 0, 1} {
		text := strings.Repeat("x", maxSize-2*maxText-len(base)+extra)
		ticket := Ticket{Version: 1, Number: 1, Kind: Task, Title: "Size <limit>", State: Open, AskedBy: who, Revision: 1, Trail: []Entry{{At: at, Who: who, What: Created, To: Open}, {At: at, Who: who, What: Commented, Text: "@" + text}}}
		data, _ := encode(ticket)
		full.Row(strconv.Itoa(len(data)), strconv.FormatBool(ticket.Full()))
	}
}
