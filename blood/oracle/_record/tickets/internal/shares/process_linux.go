package shares

import (
	"net"
	"os"
	"sync"
)

// The processes that exist while recording, by ID, with when each started. Their
// IDs are above what Linux gives out, so a real process never has one.
var (
	processMu sync.Mutex
	processes = map[int]uint64{}
)

// SetProcesses replaces them. Only recorders have it.
func SetProcesses(running map[int]uint64) {
	processMu.Lock()
	defer processMu.Unlock()
	processes = running
}

func processFacts(pid int) (parent int, start uint64, err error) {
	processMu.Lock()
	defer processMu.Unlock()
	if start, found := processes[pid]; found {
		return 1, start, nil
	}
	return 0, 0, os.ErrNotExist
}

func peerCredentials(*net.UnixConn) (pid int, uid int, err error) { return 0, 0, os.ErrInvalid }
