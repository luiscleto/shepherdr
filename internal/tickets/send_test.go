package tickets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestAnAnswerIsTypedAsThePageShowsIt(t *testing.T) {
	data, err := os.ReadFile("testdata/sent.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Kind, Option, Note, Text string
		Number                         int
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatal(err)
	}
	for _, test := range cases {
		note, err := personText("the note", test.Note)
		if err != nil {
			t.Fatal(err)
		}
		if got := AnswerText(test.Number, Answer{Kind: AnswerKind(test.Kind), Option: test.Option, Note: note}); got != test.Text {
			t.Errorf("%s:\n%q\nwant\n%q", test.Name, got, test.Text)
		}
	}
}

// A done agent can exit first, so its shell may get these lines. Nothing in them
// does more there than name a command that doesn't exist.
func TestTheFixedLinesAreSafeInAShell(t *testing.T) {
	for _, line := range []string{AnsweredLine(14), AssignedLine(14), WakeLine([]int{14}), WakeLine([]int{3, 14}), WakeLine([]int{2, 3, 14})} {
		if !regexp.MustCompile(`^Shepherdr: [A-Za-z0-9 .:,]+ shepherdr ticket show [0-9 ]*14$`).MatchString(line) {
			t.Errorf("%q", line)
		}
	}
	if AssignedPreview != strings.ReplaceAll(AssignedLine(14), "14", "N") {
		t.Errorf("preview = %q", AssignedPreview)
	}
}

func TestAnAnswerIsSentOnceAndTheTrailSaysHowItWent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	day := Answer{Kind: Choice, Option: "A. Day"}
	source := Handle(*terminal("art"))
	whole := Reply{Source: source, Text: AnswerText(1, day), Now: Whole}
	send := func(reply Reply, key string) (Ticket, int, error) {
		return store.Person().AnswerAndSend(1, 1, day, key, reply)
	}

	for name, reply := range map[string]Reply{
		"another terminal":        {Source: Handle(*terminal("pb")), Text: whole.Text, Now: Whole},
		"another text":            {Source: source, Text: whole.Text + " ", Now: Whole},
		"the agent is done now":   {Source: source, Text: whole.Text, Now: Notice},
		"the agent is idle again": {Source: source, Text: AnsweredLine(1), Now: Whole},
		"another ticket":          {Source: source, Text: AnsweredLine(2), Now: Nothing},
	} {
		ticket, of, err := send(reply, "k1")
		refused(t, Differs)(ticket, err)
		if kept, _ := store.Get(1); of != 0 || kept.State != ForYou || kept.Answer != nil {
			t.Fatalf("%s saved %+v", name, kept)
		}
	}

	answered, of, err := send(whole, "k1")
	if err != nil || of == 0 || answered.State != Finished || answered.Delivery() == nil || answered.Delivery().Result != "" || *answered.Delivery().To != *terminal("art") {
		t.Fatalf("sent = %d %v %+v", of, err, answered)
	}
	if _, again, err := send(whole, "k1"); again != 0 || err != nil {
		t.Fatalf("the same tap again = %d %v", again, err)
	}
	second, of2, err := send(whole, "k2")
	if refused(t, AlreadyAnswered)(second, err); of2 != 0 {
		t.Fatal("a second device would send")
	}
	for _, result := range []struct {
		what What
		why  Unsent
	}{{NotSent, UnsentBlocked}, {Sent, ""}} {
		if err := store.SendResult(1, of, result.what, result.why); err != nil {
			t.Fatal(err)
		}
	}
	ticket, _ := store.Get(1)
	if last := ticket.Trail[len(ticket.Trail)-1]; last.What != NotSent || last.Text != string(UnsentBlocked) || last.Who.Kind != Shepherdr || *last.Whom.Terminal != *terminal("art") || len(ticket.Trail) != of+2 {
		t.Fatalf("trail = %+v", ticket.Trail)
	}
	if delivery := ticket.Delivery(); delivery.Result != NotSent || delivery.Why != UnsentBlocked {
		t.Fatalf("delivery = %+v", delivery)
	}
}

func TestASendWithoutAResultCouldNotBeConfirmedAfterARestart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tickets")
	store := openStore(t, dir)
	must(t)(store.Agent(terminal("art")).Ask(decision("Which?")))
	day := Answer{Kind: Choice, Option: "A. Day"}
	if _, _, err := store.Person().AnswerAndSend(1, 1, day, "", Reply{Source: Handle(*terminal("art")), Text: AnsweredLine(1), Now: Notice}); err != nil {
		t.Fatal(err)
	}
	task, of, err := store.Person().NewAndSend(NewTask{Title: "Fix it", Terminal: terminal("pb"), Key: "k"}, "")
	if err != nil || of == 0 || task.Delivery() == nil || task.ToldToSend() != true {
		t.Fatalf("task = %d %v %+v", of, err, task)
	}
	must(t)(store.Person().Answer(must(t)(store.Agent(terminal("art")).Ask(decision("Only saved"))).Number, 1, day, ""))
	for range 2 {
		store.Close()
		store = openStore(t, dir)
		for number, want := range map[int]What{1: Unconfirmed, 2: Unconfirmed, 3: ""} {
			ticket, err := store.Get(number)
			if err != nil {
				t.Fatal(err)
			}
			results := 0
			for _, entry := range ticket.Trail {
				if entry.What == Unconfirmed {
					results++
				}
			}
			delivery := ticket.Delivery()
			if want == "" && (delivery != nil || results != 0) || want != "" && (delivery == nil || delivery.Result != want || results != 1) {
				t.Fatalf("#%d after a restart: %+v, %d results", number, delivery, results)
			}
		}
	}
	// Once somebody else has the task, the result is only in the trail.
	if moved := must(t)(store.Person().AssignToMe(2)); moved.Delivery() != nil {
		t.Fatalf("delivery = %+v", moved.Delivery())
	}
}

func TestATaskForAnAgentThatIsGoneIsCreatedAndSaysSo(t *testing.T) {
	store := openStore(t, filepath.Join(t.TempDir(), "tickets"))
	task, of, err := store.Person().NewAndSend(NewTask{Title: "Fix it"}, UnsentClosed)
	if err != nil || of != 0 || task.Assignee != nil || !task.ToldToSend() {
		t.Fatalf("task = %d %v %+v", of, err, task)
	}
	if delivery := task.Delivery(); delivery == nil || delivery.Result != NotSent || delivery.Why != UnsentClosed || delivery.To != nil {
		t.Fatalf("delivery = %+v", delivery)
	}
}
