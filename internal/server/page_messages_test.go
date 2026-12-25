package server

import (
	"bytes"
	"encoding/json"
	"flag"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

var updatePageMessages = flag.Bool("update", false, "write testdata/page-messages.json again")

// The page reads ticket lists, tickets and shared files strictly, so a field it
// doesn't know makes it drop the whole message. testdata/page-messages.json is
// what the server sends, with every field set at least once, and
// web/src/tickets.test.ts reads it with the page's parsers. After changing what
// the server sends, run go test ./internal/server -run TestWhatThePageReads
// -update, and teach the page any new field.
func TestWhatThePageReads(t *testing.T) {
	key := func(digit string) string { return strings.Repeat(digit, 16) }
	agent := sharedFrom{Herdr: "core", Handle: strings.Repeat("a", 24), Place: "lantern", Tab: "art", Agent: "claude-code",
		Current: &sharedTarget{WorkspaceID: "w1", PaneID: "t5", TerminalID: "core:t5"}}
	shell := sharedFrom{Herdr: "tui", Handle: strings.Repeat("b", 24), Place: "harbor"}
	who := ticketWho{Kind: tickets.Terminal, From: &agent}
	person := ticketWho{Kind: tickets.ThePerson}
	answer := ticketAnswer{Kind: tickets.Choice, Option: "Blue", Note: "Keep the **old** one too.", At: 4}
	summary := ticketSummary{
		Number: 3, Kind: tickets.Decision, State: tickets.ForYou, Title: "Which colour?", Space: key("1"), Projects: []string{key("2")}, PutBy: &who,
		AskedBy: who, WrittenBy: who, AskedAt: 1, ChangedAt: 4, Assignee: &ticketAssignee{Who: who, By: who, At: 2}, Removed: []sharedFrom{agent},
		Watchers:      []ticketWatcher{{From: agent, Why: tickets.WhyAsked, Since: 1, Wakes: true, Waiting: true}, {From: shell, Why: tickets.WhyPerson, Since: 2}},
		WakingStopped: true, Options: []string{"Blue", "Green"}, Review: &ticketReview{By: who, WrittenBy: who, At: 3, Text: "Look at the edges."}, Answer: &answer,
		Files:   []ticketFile{{ID: strings.Repeat("c", 32), Name: "bay.png", Size: 2048, Kind: shares.KindImage, Tag: "PNG", By: who, Round: 1}},
		WaitsOn: []int{2}, Revision: 5, Reply: &ticketReply{Form: tickets.Nothing, Why: tickets.UnsentOtherAgent},
		Delivery: &ticketDelivery{Result: "not_sent", To: &agent, Why: tickets.UnsentBlocked}, Changes: 2,
	}
	// Every value the server can send for these is in the messages too, so the page
	// can't drop a ticket for one it doesn't know.
	for index, why := range constants(t, "Why") {
		summary.Watchers = append(summary.Watchers, ticketWatcher{From: agent, Why: tickets.Why(why), Since: int64(index)})
	}
	listed := []ticketSummary{summary}
	kinds := constants(t, "Kind")
	for index, state := range constants(t, "State") {
		listed = append(listed, ticketSummary{Number: 4 + index, Kind: tickets.Kind(kinds[index%len(kinds)]), State: tickets.State(state), Title: "Boats",
			AskedBy: person, WrittenBy: person, Projects: []string{}, Watchers: []ticketWatcher{}, Files: []ticketFile{}, WaitsOn: []int{}})
	}
	whoKinds := constants(t, "WhoKind")
	detail := ticketDetail{ticketSummary: summary, Body: "Pick one.", Full: true, Trail: []ticketEntry{
		{At: 4, Who: person, What: tickets.Answered, Whom: &who, Text: "Keep it", Answer: &answer, Ticket: 2},
		{At: 5, Who: person, What: tickets.TerminalMoved, Whom: &who, Was: &who},
	}}
	for index, what := range constants(t, "What") {
		by := ticketWho{Kind: tickets.WhoKind(whoKinds[index%len(whoKinds)])}
		if by.Kind == tickets.Terminal {
			by = who
		}
		detail.Trail = append(detail.Trail, ticketEntry{At: 5, Who: by, What: tickets.What(what), Ticket: 2})
	}
	messages := map[string]any{
		"tickets": ticketsMessage{Type: "tickets", Epoch: strings.Repeat("d", 32), Tickets: listed,
			Projects: []ticketProject{{ID: key("2"), Name: "Boats", Spaces: []string{key("1")}, By: who, Revision: 1}},
			Spaces:   []ticketSpace{{Key: key("1"), Herdr: "core", ID: "w1", Name: "lantern", Closed: true, Parent: key("3")}},
			Latest:   []ticketLatest{{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", Project: key("2")}}, Gone: []string{shell.Handle},
			ProjectsUnreadable: true, Waking: true, Assigning: true, OldCore: true},
		"ticket": ticketResponse{Ticket: &detail, Reason: tickets.Stale, Text: "the ticket changed; look at it again"},
		"move":   ticketMoveResponse{Moved: []int{3}, Skipped: moveSkips(t), Reason: moveAlready, Text: "these tickets were already moved"},
		"shared": sharedMessage{Type: "shared", Epoch: strings.Repeat("d", 32), Files: []sharedFile{
			{ID: strings.Repeat("c", 32), Name: "bay.png", Size: 2048, SharedAt: 1, Seen: true, Kind: shares.KindImage, Tag: "PNG", From: &agent},
		}},
	}
	data, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for name, message := range messages {
		everyField(t, name, reflect.TypeOf(message), []any{decoded[name]})
	}
	const path = "testdata/page-messages.json"
	if *updatePageMessages {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if saved, err := os.ReadFile(path); err != nil || !bytes.Equal(saved, data) {
		t.Fatalf("%s isn't what the server sends: run this test with -update (%v)", path, err)
	}
}

// moveSkips are a skipped ticket for every reason the server can give.
func moveSkips(t *testing.T) []ticketSkipped {
	var skipped []ticketSkipped
	for index, why := range constants(t, "Skip") {
		skipped = append(skipped, ticketSkipped{Number: 4 + index, Why: tickets.Skip(why)})
	}
	return skipped
}

// everyField fails for each field of the type, at any depth, that none of the
// decoded values has, and for each list that is always empty.
func everyField(t *testing.T, path string, of reflect.Type, values []any) {
	for of.Kind() == reflect.Pointer {
		of = of.Elem()
	}
	switch of.Kind() {
	case reflect.Struct:
		for _, field := range reflect.VisibleFields(of) {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if field.Anonymous || !field.IsExported() || name == "-" {
				continue
			}
			var inner []any
			for _, value := range values {
				if item, set := value.(map[string]any)[name]; set {
					inner = append(inner, item)
				}
			}
			if len(inner) == 0 {
				t.Errorf("%s.%s is never set", path, name)
				continue
			}
			everyField(t, path+"."+name, field.Type, inner)
		}
	case reflect.Slice:
		var inner []any
		for _, value := range values {
			inner = append(inner, value.([]any)...)
		}
		if len(inner) == 0 {
			t.Errorf("%s is always empty", path)
		}
		everyField(t, path+"[]", of.Elem(), inner)
	}
}

// constants are the values of every constant of the named type in
// internal/tickets, read from its source, so that a new one is in the messages
// without a change here.
func constants(t *testing.T, typeName string) []string {
	t.Helper()
	paths, err := filepath.Glob("../tickets/*.go")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	files := token.NewFileSet()
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			group, isGroup := declaration.(*ast.GenDecl)
			if !isGroup || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				constant := spec.(*ast.ValueSpec)
				if name, named := constant.Type.(*ast.Ident); !named || name.Name != typeName {
					continue
				}
				for _, value := range constant.Values {
					literal, isLiteral := value.(*ast.BasicLit)
					if !isLiteral || literal.Kind != token.STRING {
						t.Fatalf("%s: a %s that isn't a plain string", files.Position(value.Pos()), typeName)
					}
					text, err := strconv.Unquote(literal.Value)
					if err != nil {
						t.Fatal(err)
					}
					values = append(values, text)
				}
			}
		}
	}
	if len(values) == 0 {
		t.Fatalf("internal/tickets has no %s", typeName)
	}
	return values
}

// The page writes a refusal as a sentence, with its own capital and full stop,
// so no refusal's text may end in one.
func TestRefusalsLeaveTheFullStopToThePage(t *testing.T) {
	files := token.NewFileSet()
	for _, folder := range []string{".", "../tickets"} {
		paths, err := filepath.Glob(filepath.Join(folder, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(files, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				var text ast.Expr
				switch node := node.(type) {
				case *ast.CallExpr:
					if name, named := node.Fun.(*ast.Ident); named && name.Name == "refuse" && len(node.Args) > 1 {
						text = node.Args[1]
					}
				case *ast.KeyValueExpr:
					if key, named := node.Key.(*ast.Ident); named && key.Name == "Text" {
						text = node.Value
					}
				}
				if literal, isLiteral := text.(*ast.BasicLit); isLiteral && literal.Kind == token.STRING {
					if value, err := strconv.Unquote(literal.Value); err == nil && strings.HasSuffix(value, ".") {
						t.Errorf("%s: %q ends in a full stop", files.Position(literal.Pos()), value)
					}
				}
				return true
			})
		}
	}
}
