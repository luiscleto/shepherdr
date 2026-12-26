package main

import (
	"bufio"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/access"
)

// TestSideFolders puts the same strange folder before both and compares what
// a start and a command say, and what is there afterwards.
func TestSideFolders(t *testing.T) {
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
	good, err := os.ReadFile(filepath.Join(os.Getenv("SIDE_STATES"), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(path string, data []byte, mode os.FileMode) {
		must(os.WriteFile(path, data, 0o600))
		must(os.Chmod(path, mode))
	}
	foreign := func(path string) { must(os.Chown(path, 1, 1)) }
	for _, each := range []struct {
		name string
		make func(folder, state, lock string)
	}{
		{"as it should be", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, good, 0o600) }},
		{"no folder", func(folder, state, lock string) {}},
		{"no folder above", func(folder, state, lock string) { must(os.Remove(filepath.Dir(folder))) }},
		{"an empty folder", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)) }},
		{"a folder others can read", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Chmod(folder, 0o755))
		}},
		{"a folder others can enter", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Chmod(folder, 0o701))
		}},
		{"a file for the folder", func(folder, state, lock string) { put(folder, nil, 0o600) }},
		{"a link to the folder", func(folder, state, lock string) {
			must(os.Mkdir(folder+"-real", 0o700))
			put(filepath.Join(folder+"-real", "access.json"), good, 0o600)
			must(os.Symlink(folder+"-real", folder))
		}},
		{"a link that leads nowhere for the folder", func(folder, state, lock string) { must(os.Symlink(folder+"-real", folder)) }},
		{"a folder without writing", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(lock, nil, 0o600)
			must(os.Chmod(folder, 0o500))
		}},
		{"a folder without writing or a lock", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Chmod(folder, 0o500))
		}},
		{"a folder without entering", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Chmod(folder, 0o600))
		}},
		{"a state others can read", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, good, 0o640) }},
		{"a state that can't be read", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, good, 0) }},
		{"a state that can't be written", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, good, 0o400) }},
		{"a state that can be run", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, good, 0o700) }},
		{"a link for the state", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state+"-real", good, 0o600)
			must(os.Symlink(state+"-real", state))
		}},
		{"a folder for the state", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); must(os.Mkdir(state, 0o700)) }},
		{"a state with a second name", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Link(state, folder+"-second"))
		}},
		{"an empty state", func(folder, state, lock string) { must(os.Mkdir(folder, 0o700)); put(state, nil, 0o600) }},
		{"a state of 1 MiB", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, append([]byte(strings.Repeat(" ", 1<<20-len(good))), good...), 0o600)
		}},
		{"a state above 1 MiB", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, append([]byte(strings.Repeat(" ", 1<<20-len(good)+1)), good...), 0o600)
		}},
		{"a state with nulls behind it", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, append(append([]byte{}, good...), 0, 0), 0o600)
		}},
		{"a lock others can read", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(lock, nil, 0o644)
		}},
		{"a lock with something in it", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(lock, []byte("x"), 0o600)
		}},
		{"a link for the lock", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(lock+"-real", nil, 0o600)
			must(os.Symlink(lock+"-real", lock))
		}},
		{"a folder for the lock", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			must(os.Mkdir(lock, 0o700))
		}},
		{"a file from a write that was cut off", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(filepath.Join(folder, ".access-1"), []byte("{"), 0o600)
		}},
		// These three need a user who may give files away: run them as root of a namespace,
		// `unshare --map-root-user --map-auto`.
		{"a folder of somebody else", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			foreign(folder)
		}},
		{"a state of somebody else", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			foreign(state)
		}},
		{"a lock of somebody else", func(folder, state, lock string) {
			must(os.Mkdir(folder, 0o700))
			put(state, good, 0o600)
			put(lock, nil, 0o600)
			foreign(lock)
		}},
	} {
		if strings.HasSuffix(each.name, "of somebody else") && os.Geteuid() != 0 {
			continue
		}
		for _, how := range []string{"open", "open with an address", "open with a lifetime", "invite", "devices", "reset"} {
			t.Run(each.name+", "+how, func(t *testing.T) {
				root := t.TempDir()
				defer func() {
					for _, one := range []string{"a", "b"} {
						_ = os.Chmod(filepath.Join(root, one, "state"), 0o700)
					}
				}()
				s := &side{t: t, random: random, notices: &sideNotices{}, in: in, out: bufio.NewReader(out),
					clock: &sideClock{now: time.Date(2026, 12, 25, 11, 0, 0, 0, time.UTC)}, theirs: filepath.Join(root, "a", "state"), ours: filepath.Join(root, "b", "state"), asked: map[string]int{}}
				access.SideNow = s.clock.Now
				for _, folder := range []string{s.theirs, s.ours} {
					must(os.Mkdir(filepath.Dir(folder), 0o700))
					each.make(folder, filepath.Join(folder, "access.json"), filepath.Join(folder, "access.lock"))
				}
				said, worked := "", false
				note := func(theirs, ours string) {
					said = theirs
					worked = !strings.HasPrefix(theirs, "error:")
					if theirs != ours {
						t.Errorf("  Go %.400q\nours %.400q", theirs, ours)
					}
				}
				s.next()
				if strings.HasPrefix(how, "open") {
					origin, lifetime := "", "-"
					if how == "open with an address" {
						origin = sideOrigin
					} else if how == "open with a lifetime" {
						lifetime = "3d"
					}
					theirs := ""
					result, err := access.OpenProtected(access.OpenOptions{Path: filepath.Join(s.theirs, "access.json"), PublicOrigin: origin,
						SessionLifetime: ownLifetime(lifetime), SessionLifetimeSet: lifetime != "-", Now: s.clock.now})
					if err != nil {
						theirs = plainError(err, s.theirs)
					} else {
						if result.BootstrapToken != "" {
							theirs = result.Origin.InvitationURL(result.BootstrapToken)
						}
						result.Store.Close()
					}
					ours := s.tell("open", filepath.Join(s.ours, "access.json"), origin, lifetime)[0]
					if !strings.HasPrefix(ours, "error:") {
						s.tell("close")
					}
					note(theirs, strings.ReplaceAll(ours, s.ours, "FOLDER"))
				} else {
					theirs := ""
					stdout := os.Stdout
					os.Stdout, _ = os.OpenFile(os.DevNull, os.O_WRONLY, 0)
					err := runAccessCommand([]string{how}, filepath.Join(s.theirs, "access.json"), filepath.Join(root, "n", "notifications.json"))
					os.Stdout.Close()
					os.Stdout = stdout
					ours := s.tell("command", filepath.Join(s.ours, "access.json"), how)[0]
					if err != nil {
						theirs = plainError(err, s.theirs)
					} else if !strings.HasPrefix(ours, "error:") {
						theirs = ours // What it prints is compared by TestSide.
					}
					note(theirs, strings.ReplaceAll(ours, s.ours, "FOLDER"))
				}
				theirs, ours := listing(filepath.Dir(s.theirs)), listing(filepath.Dir(s.ours))
				if theirs != ours {
					t.Errorf("left behind:\n  Go %.1500q\nours %.1500q", theirs, ours)
				}
				if worked {
					said = "works"
				}
				t.Logf("%.200s", said)
			})
		}
	}
}

// listing is every file under a folder, with its mode and what it holds.
func listing(root string) string {
	var out strings.Builder
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		name, _ := filepath.Rel(root, path)
		if err != nil {
			out.WriteString(name + " can't be read\n")
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		out.WriteString(name + " " + info.Mode().String())
		if info.Mode().IsRegular() {
			data, _ := os.ReadFile(path)
			out.WriteString(" " + string(withLists(data)))
		}
		out.WriteString("\n")
		return nil
	})
	return out.String()
}
