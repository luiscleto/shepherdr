package server

import (
	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
)

// AgentTerminals are the terminals with an agent, in Home's order and as Home
// shows them now, for shepherdr ticket agents. Their Source has no process: a
// terminal is read fresh once an agent names it. It reports false when no Herdr
// can be reached.
func (s *Server) AgentTerminals() (list []shares.LiveAgent, reached bool) {
	for _, followed := range []struct {
		backend   herdr.Backend
		projector *herdr.Projector
	}{{herdr.BackendCore, s.coreProjector}, {herdr.BackendTUI, s.projector}} {
		state := followed.projector.Current()
		if !live(state) {
			continue
		}
		reached = true
		spaces := openSpaces(followed.backend, state.Snapshot, state.Home, nil)
		var add func(workspaces []herdr.Workspace)
		add = func(workspaces []herdr.Workspace) {
			for _, workspace := range workspaces {
				for _, tab := range workspace.Tabs {
					for _, terminal := range tab.Terminals {
						if terminal.Agent == nil {
							continue
						}
						labels, _ := shareTerminal(state.Home, terminal.PaneID, followed.backend == herdr.BackendCore)
						list = append(list, shares.LiveAgent{Status: string(terminal.Agent.Status), Name: terminal.OwnName, Space: terminalSpace(spaces, state.Snapshot, terminal.PaneID), Source: shares.Source{
							Herdr: string(followed.backend), PaneID: terminal.PaneID, TerminalID: terminal.TerminalID,
							Place: labels.Place, Tab: labels.Tab, Agent: labels.Agent,
						}})
					}
				}
				add(workspace.Worktrees)
			}
		}
		add(state.Home.Workspaces)
	}
	return list, reached
}
