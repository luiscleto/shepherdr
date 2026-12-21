package tickets

import (
	"slices"
	"strings"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// An agent can link a shared file whose ID it has. It can't list, read or delete
// shared files: the only thing it learns is the name, size and kind of a file it
// could already name, on the ticket.

// sharedAddress comes before the ID in the address shepherdr share prints.
const sharedAddress = "/#shared="

// fileID is the ID in what an agent typed for a shared file: the ID itself or an
// address.
func fileID(typed string) string {
	if _, id, found := strings.Cut(typed, sharedAddress); found {
		return id
	}
	return typed
}

// linkFiles links files that are already shared, all of them or none.
func (svc Service) linkFiles(agent Agent, number int, files []string) (Ticket, error) {
	var records []shares.Record
	for _, typed := range files {
		// A wrong ID, a deleted one and no ID at all get the same answer.
		record, found := svc.File(fileID(typed))
		if !found {
			return Ticket{}, refuse(NotFound, "there's no shared file with that ID")
		}
		records = append(records, record)
	}
	return agent.LinkShared(number, records)
}

// LinkShared adds files that are already shared. One that is there already stays
// as it is.
func (a Agent) LinkShared(number int, records []shares.Record) (Ticket, error) {
	return a.store.change(number, func(t *Ticket) error {
		for _, record := range records {
			if slices.ContainsFunc(t.Files, func(file File) bool { return file.ShareID == record.ID }) {
				continue
			}
			if len(t.Files) >= maxFiles {
				return refuse(Full, "#%d can have at most %d files, so nothing was linked", number, maxFiles)
			}
			t.link(record, a.who)
		}
		return nil
	})
}

func (t *Ticket) link(record shares.Record, by Who) {
	_, kind := shares.TypeOf(record.Name)
	t.Files = append(t.Files, File{ShareID: record.ID, Name: record.Name, Size: record.Size, Kind: kind, By: by})
	t.Revision++
	t.add(Entry{Who: by, What: FileLinked, Text: record.Name})
}

// WithOpenLinks calls do with those of ids that are linked to a ticket that isn't
// Finished or Dropped. No ticket changes until do returns, so what do decides
// from them holds while it acts.
func (s *Store) WithOpenLinks(ids []string, do func(linked []string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var linked []string
	for _, id := range ids {
		for _, t := range s.tickets {
			if !t.State.Over() && slices.ContainsFunc(t.Files, func(file File) bool { return file.ShareID == id }) {
				linked = append(linked, id)
				break
			}
		}
	}
	do(linked)
}
