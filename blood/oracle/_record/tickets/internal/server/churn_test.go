package server

import (
	crand "crypto/rand"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/tickets"
)

// churnBench is today's Shepherdr on the folder that ORACLE_FOLDER names.
func churnBench(t *testing.T) *bench {
	folder := os.Getenv("ORACLE_FOLDER")
	if folder == "" {
		t.Skip("ORACLE_FOLDER isn't set")
	}
	real := crand.Reader
	b := newBench(t, "")
	crand.Reader = real
	b.folder = folder
	if said := b.open(); said != "opened" {
		t.Fatal(said)
	}
	return b
}

// TestChurn changes tickets until it is killed, and says each change that was saved.
// blood/tickets/check/churn.blood does the same.
func TestChurn(t *testing.T) {
	b := churnBench(t)
	seed, _ := strconv.ParseUint(os.Getenv("ORACLE_SEED"), 10, 64)
	r := rand.New(rand.NewPCG(seed, 1))
	b.store.Observe(func(change tickets.Change) {
		fmt.Fprintf(os.Stdout, "saved %d %d\n", change.Ticket.Number, len(change.Ticket.Trail))
	})
	for step := range 1_000_000 {
		number := 1 + r.IntN(30)
		body := map[string]any{"number": number}
		name := pick(r, []string{"new", "new", "comment", "comment", "comment", "comment", "edit", "waits-on/add", "delete", "projects/save", "waking"})
		long := strings.Repeat("word ", r.IntN(1500))
		switch name {
		case "new":
			body = map[string]any{"title": fmt.Sprint("Go ", step), "text": long, "to": "nobody", "key": fmt.Sprintf("%032x", r.Uint64())}
		case "comment":
			body["text"], body["key"] = "Go: "+long, fmt.Sprintf("%032x", r.Uint64())
		case "edit":
			body["title"] = fmt.Sprint("Go again ", step)
		case "waits-on/add":
			body["ticket"] = 1 + r.IntN(30)
		case "projects/save":
			body = map[string]any{"name": fmt.Sprint("Go ", step), "spaces": []string{}}
		case "waking":
			body = map[string]any{"on": r.IntN(2) == 0}
		}
		data, _ := json.Marshal(body)
		if answer := b.request(http.MethodPost, "/api/tickets/"+name, data); name == "delete" && strings.HasPrefix(answer, "200") {
			fmt.Fprintf(os.Stdout, "deleted %d\n", number)
		}
	}
}

// TestState says what is in the folder.
func TestState(t *testing.T) {
	b := churnBench(t)
	data, err := json.Marshal(b.server.ticketList())
	if err != nil {
		t.Fatal(err)
	}
	for _, note := range b.notes {
		fmt.Println("note", note)
	}
	fmt.Printf("list %s\n", data)
	for _, ticket := range b.store.List() {
		fmt.Printf("ticket %d %d\n", ticket.Number, len(ticket.Trail))
	}
	fmt.Println(b.look())
}
