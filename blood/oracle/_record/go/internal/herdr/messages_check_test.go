package herdr

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// TestCheckMessages projects the recorded Herdr Core replies again and looks
// for each recorded Home message among the results, so the two sides of a
// recording are known to belong together.
func TestCheckMessages(t *testing.T) {
	for _, scene := range []string{"home", "home-lost", "home-app-closed"} {
		data, err := os.ReadFile(filepath.Join(os.Getenv("ORACLE_OUT"), "messages", scene+".tsv"))
		if err != nil {
			t.Fatal(err)
		}
		var read CoreRead
		if scene == "home-app-closed" {
			read.AppWindow = AppWindowClosed
		}
		var results []Home
		found, missing := 0, 0
		lines := strings.Split(string(data), "\n")
		for number, line := range lines[1:] {
			fields := strings.Split(line, "\t")
			if len(fields) < 8 || fields[3] == "page" {
				continue
			}
			if same, ok := strings.CutPrefix(fields[6], "same as line "); ok {
				at, err := strconv.Atoi(same)
				if err != nil {
					t.Fatal(err)
				}
				fields[7] = strings.Split(lines[at-1], "\t")[7]
			}
			payload := []byte(unescape(t, fields[7]))
			if fields[1] == "core" && fields[3] == "core" {
				var reply struct {
					Result struct {
						Core      struct{ ID string }
						Terminals []CoreTerminal
						Value     json.RawMessage
						Version   json.RawMessage
					}
				}
				if json.Unmarshal(payload, &reply) != nil {
					continue
				}
				if reply.Result.Core.ID != "" {
					read.CoreID = reply.Result.Core.ID
					continue
				}
				if reply.Result.Terminals != nil {
					read.Terminals = reply.Result.Terminals
				} else if reply.Result.Version != nil {
					read.Document = reply.Result.Value
				} else {
					continue
				}
				folder := ""
				for _, terminal := range read.Terminals {
					if at := strings.Index(terminal.CWD, "/home/work"); at > 0 {
						folder = terminal.CWD[:at+5]
					}
				}
				// Shepherdr looks for repositories in the background, so a Home
				// goes out without checkout_path before one with it.
				for _, lookup := range []func(string) string{nil, repository} {
					if _, home, err := projectCore(read, folder, lookup); err == nil {
						results = append(results, home)
					}
				}
			}
			var message struct {
				Core *struct {
					Connection string
					Home       json.RawMessage
				}
			}
			if fields[1] != "page" || json.Unmarshal(payload, &message) != nil || message.Core == nil || message.Core.Connection != "live" {
				continue
			}
			ok := false
			for index := len(results) - 1; index >= 0 && !ok; index-- {
				ok = sameHome(t, results[index], message.Core.Home)
			}
			if ok {
				found++
			} else {
				missing++
				t.Logf("%s line %d has no matching replies", scene, number+2)
			}
		}
		t.Logf("%s: %d Home messages follow from recorded replies, %d don't", scene, found, missing)
		if found == 0 || missing > 0 {
			t.Fail()
		}
	}
}

// repository answers what Shepherdr finds on the disk: of the folders that the
// scenes make, only lantern is a repository.
func repository(folder string) string {
	before, _, found := strings.Cut(folder+"/", "/home/work/lantern/")
	if !found {
		return ""
	}
	return before + "/home/work/lantern"
}

func sameHome(t *testing.T, want Home, got json.RawMessage) bool {
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if json.Unmarshal(data, &a) != nil || json.Unmarshal(got, &b) != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func unescape(t *testing.T, field string) string {
	var out strings.Builder
	for index := 0; index < len(field); index++ {
		if field[index] != '\\' {
			out.WriteByte(field[index])
		} else if field[index+1] == '\\' {
			out.WriteByte('\\')
			index++
		} else {
			value, err := strconv.ParseUint(field[index+2:index+4], 16, 8)
			if err != nil {
				t.Fatal(err)
			}
			out.WriteByte(byte(value))
			index += 3
		}
	}
	return out.String()
}
