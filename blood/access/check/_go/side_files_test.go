package main

import (
	"bufio"
	"crypto/rand"
	mathrand "math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/access"
)

// TestSideFiles lets both read many files that something else changed, and
// lists every kind of difference. SIDE_STATES has the files to begin with.
func TestSideFiles(t *testing.T) {
	seconds, _ := strconv.Atoi(os.Getenv("SIDE_SECONDS"))
	seed, _ := strconv.ParseUint(os.Getenv("SIDE_SEED"), 10, 64)
	random := &orderReader{real: rand.Reader}
	rand.Reader = random
	program := exec.Command(os.Getenv("SIDE_OURS"))
	program.Env, program.Stderr = []string{}, os.Stderr
	in, _ := program.StdinPipe()
	out, _ := program.StdoutPipe()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer program.Wait()
	defer in.Close()
	root := t.TempDir()
	s := &side{t: t, dice: mathrand.New(mathrand.NewPCG(seed, 1)), random: random, notices: &sideNotices{}, in: in, out: bufio.NewReaderSize(out, 1<<20),
		clock: &sideClock{now: time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)}, theirs: filepath.Join(root, "a"), ours: filepath.Join(root, "b"), asked: map[string]int{}}
	access.SideNow = s.clock.Now
	for _, folder := range []string{s.theirs, s.ours} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	names, _ := filepath.Glob(filepath.Join(os.Getenv("SIDE_STATES"), "*.json"))
	files, good := 0, 0
	seen := map[string]bool{}
	for end := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(end); files++ {
		data, err := os.ReadFile(names[s.pick(len(names))])
		if err != nil {
			t.Fatal(err)
		}
		if s.pick(4) == 0 {
			data = s.spoil(data)
		} else {
			for range 1 + s.pick(2) {
				data = s.revalue(data)
			}
		}
		for _, folder := range []string{s.theirs, s.ours} {
			if err := os.WriteFile(filepath.Join(folder, "access.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		s.next()
		theirs := ""
		// With a lifetime given, both write the file again.
		result, err := access.OpenProtected(access.OpenOptions{Path: filepath.Join(s.theirs, "access.json"), SessionLifetime: "7d", SessionLifetimeSet: true, Now: s.clock.now})
		if err == nil {
			manager, managerErr := access.NewManager(result.Store, s.clock)
			if err = managerErr; err == nil {
				manager.Close()
			}
			if result.BootstrapToken != "" {
				theirs = result.Origin.InvitationURL(result.BootstrapToken)
			}
			result.Store.Close()
		}
		if err != nil {
			theirs = plainError(err, s.theirs)
		}
		ours := s.tell("open", filepath.Join(s.ours, "access.json"), "", "7d")[0]
		if theirs == ours && err == nil {
			good++
			s.tell("close")
		} else if len(ours) < 6 || ours[:6] != "error:" {
			s.tell("close")
		}
		a, _ := os.ReadFile(filepath.Join(s.theirs, "access.json"))
		b, _ := os.ReadFile(filepath.Join(s.ours, "access.json"))
		if err == nil {
			a, b = withLists(a), withLists(b)
		}
		kind := ""
		if theirs != ours {
			kind = "  Go " + theirs[:min(len(theirs), 400)] + "\nours " + ours[:min(len(ours), 400)]
		} else if !slices.Equal(a, b) {
			at := 0
			for at < min(len(a), len(b)) && a[at] == b[at] {
				at++
			}
			kind = "file:   Go " + strconv.Quote(string(a[max(0, at-60):min(len(a), at+40)])) + "\nours " + strconv.Quote(string(b[max(0, at-60):min(len(b), at+40)]))
		}
		if kind != "" && !seen[kind] {
			seen[kind] = true
			if len(seen) < 25 {
				t.Errorf("%s", kind)
			}
		}
	}
	t.Logf("%d files, %d of them accepted, %d kinds of difference", files, good, len(seen))
}
