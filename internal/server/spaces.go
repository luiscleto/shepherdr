package server

import (
	"slices"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// openSpaces are the spaces or workspaces one read shows open, in Home's order.
// They come from the snapshot, because Home leaves out a Herdr Core space with
// no live terminal. Other terminals isn't a space.
func openSpaces(backend herdr.Backend, snapshot herdr.Snapshot, home herdr.Home, connection *uint64) []shares.Space {
	worktrees := map[string][]string{}
	parent := map[string]string{}
	for _, workspace := range home.Workspaces {
		for _, worktree := range workspace.Worktrees {
			worktrees[workspace.ID] = append(worktrees[workspace.ID], worktree.ID)
			parent[worktree.ID] = workspace.ID
		}
	}
	terminals := map[string][]string{}
	if backend == herdr.BackendTUI {
		for _, pane := range snapshot.Panes {
			if pane.TerminalID != "" {
				terminals[pane.WorkspaceID] = append(terminals[pane.WorkspaceID], pane.TerminalID)
			}
		}
	}
	byID := make(map[string]shares.Space, len(snapshot.Workspaces))
	for _, workspace := range snapshot.Workspaces {
		byID[workspace.WorkspaceID] = shares.Space{
			Herdr: string(backend), ID: workspace.WorkspaceID, Name: workspace.Label, Connection: connection,
			Terminals: slices.Sorted(slices.Values(terminals[workspace.WorkspaceID])),
		}
	}
	spaces := make([]shares.Space, 0, len(byID))
	for _, workspace := range snapshot.Workspaces {
		if _, grouped := parent[workspace.WorkspaceID]; grouped {
			continue
		}
		space := byID[workspace.WorkspaceID]
		spaces = append(spaces, space)
		for _, id := range worktrees[workspace.WorkspaceID] {
			worktree := byID[id]
			worktree.Parent = &space
			spaces = append(spaces, worktree)
		}
	}
	return spaces
}

// terminalSpace is the space a terminal is in, nil for none.
func terminalSpace(spaces []shares.Space, snapshot herdr.Snapshot, paneID string) *shares.Space {
	for _, pane := range snapshot.Panes {
		if pane.PaneID != paneID {
			continue
		}
		for _, space := range spaces {
			if space.ID == pane.WorkspaceID {
				return &space
			}
		}
	}
	return nil
}

// herdrConnection is the projector's connection while its Home is live. Each
// break in following Herdr starts another one.
func herdrConnection(projector *herdr.Projector) *uint64 {
	state := projector.Current()
	if state.Connection != herdr.ConnectionLive || state.LastKnown {
		return nil
	}
	return &state.Gap
}

// duringConnection runs a read and returns the connection it was within, nil
// when there was none or it broke meanwhile.
func duringConnection(projector *herdr.Projector, read func() error) (*uint64, error) {
	before := herdrConnection(projector)
	if err := read(); err != nil {
		return nil, err
	}
	after := herdrConnection(projector)
	if before == nil || after == nil || *before != *after {
		return nil, nil
	}
	return after, nil
}

// WatchSpaces tells store which spaces are open each time projector publishes
// Home, after next.
func WatchSpaces(projector *herdr.Projector, backend herdr.Backend, store *tickets.Store, next herdr.PublishedSnapshotObserver) herdr.PublishedSnapshotObserver {
	return spaceWatch{projector: projector, backend: backend, store: store, next: next}
}

type spaceWatch struct {
	projector *herdr.Projector
	backend   herdr.Backend
	store     *tickets.Store
	next      herdr.PublishedSnapshotObserver
}

func (w spaceWatch) ObservePublishedSnapshot(snapshot herdr.Snapshot, baseline bool) {
	if w.next != nil {
		w.next.ObservePublishedSnapshot(snapshot, baseline)
	}
	// The projector calls this before it can publish again, so its state is the
	// one this snapshot is from.
	state := w.projector.Current()
	see := w.store.SeeSpaces
	if snapshot.NoLayout {
		see = w.store.SeeSomeSpaces
	}
	see(string(w.backend), state.Gap, openSpaces(w.backend, snapshot, state.Home, &state.Gap))
}
