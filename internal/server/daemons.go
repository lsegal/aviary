package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/lsegal/aviary/internal/channels"
	"github.com/lsegal/aviary/internal/saferestart"
)

// daemonChannelSource is the part of *channels.Manager the daemon handlers
// use, so tests can substitute managed daemons without real subprocesses.
type daemonChannelSource interface {
	List() []channels.ChannelStatus
	SubscribeLogs(key string) (history []string, live <-chan string, unsub func(), ok bool)
	Restart(ctx context.Context, key string, msgFn func(agentName, channelType, configuredID string, ch channels.Channel, msg channels.IncomingMessage)) error
}

// serverStartTime records when the aviary process started (package-load time).
var serverStartTime = time.Now()

// DaemonStatus describes a single running daemon or integration service.
type DaemonStatus struct {
	Name       string  `json:"name"`          // display name, e.g. "aviary", "myagent/signal/0"
	Type       string  `json:"type"`          // "server", "signal", "slack", "discord"
	PID        int     `json:"pid,omitempty"` // process ID (0 = no subprocess)
	Addr       string  `json:"addr,omitempty"`
	Started    string  `json:"started"`
	Uptime     string  `json:"uptime"`
	CPUPercent float64 `json:"cpu_percent"` // -1 = unavailable
	RSSBytes   uint64  `json:"rss_bytes"`
	Status     string  `json:"status"`          // "running", "sleeping", "gone", "error", etc.
	Error      string  `json:"error,omitempty"` // last error message, set when status == "error"
	Managed    bool    `json:"managed"`         // true = aviary owns and monitors the process
	// Agents lists every agent whose channels use this daemon, sorted. A managed
	// daemon shared by several agents appears once, named by its first key.
	Agents []string `json:"agents,omitempty"`
}

// daemonsHandler handles GET /api/daemons.
// Returns a JSON array of all running daemon/service entries.
func (s *Server) daemonsHandler(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	port := s.cfg.Server.Port
	if port == 0 {
		port = 16677
	}

	// Aviary process itself — use Go runtime for memory.
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	selfPID := os.Getpid()
	selfStats, _ := s.sampler.Get(selfPID)
	if selfStats.Status == "" {
		selfStats.Status = "running"
	}

	daemons := []DaemonStatus{
		{
			Name:       "aviary",
			Type:       "server",
			PID:        selfPID,
			Addr:       fmt.Sprintf(":%d", port),
			Started:    serverStartTime.UTC().Format(time.RFC3339),
			Uptime:     fmtUptime(now.Sub(serverStartTime)),
			CPUPercent: selfStats.CPUPercent,
			RSSBytes:   ms.Sys, // Go runtime total memory from OS
			Status:     selfStats.Status,
			Managed:    false,
		},
	}

	// Sort by key so the list and each shared daemon's name are stable across
	// calls, whatever order the source returns channels in.
	statuses := slices.Clone(s.daemonChannels.List())
	slices.SortFunc(statuses, func(a, b channels.ChannelStatus) int { return strings.Compare(a.Key, b.Key) })

	// groups maps a shared daemon's identity to its index in daemons, so later
	// channels using the same daemon add their agent instead of a new entry.
	groups := map[string]int{}
	for _, cs := range statuses {
		if group := daemonGroupKey(cs); group != "" {
			if i, ok := groups[group]; ok {
				if cs.Agent != "" && !slices.Contains(daemons[i].Agents, cs.Agent) {
					daemons[i].Agents = append(daemons[i].Agents, cs.Agent)
					slices.Sort(daemons[i].Agents)
				}
				continue
			}
			groups[group] = len(daemons)
		}
		d := DaemonStatus{
			Name:       cs.Key,
			Type:       cs.Type,
			Started:    cs.Started.UTC().Format(time.RFC3339),
			Uptime:     fmtUptime(now.Sub(cs.Started)),
			CPUPercent: -1,
			Status:     "running",
			Managed:    false,
		}
		if cs.Agent != "" {
			d.Agents = []string{cs.Agent}
		}
		if cs.Error != "" {
			d.Status = "error"
			d.Error = cs.Error
		}
		if cs.Daemon != nil {
			d.Addr = cs.Daemon.Addr
			d.Managed = !cs.Daemon.External
			if cs.Daemon.PID > 0 {
				d.PID = cs.Daemon.PID
				if !cs.Daemon.Started.IsZero() {
					d.Started = cs.Daemon.Started.UTC().Format(time.RFC3339)
					d.Uptime = fmtUptime(now.Sub(cs.Daemon.Started))
				}
				if stats, ok := s.sampler.Get(cs.Daemon.PID); ok {
					d.CPUPercent = stats.CPUPercent
					d.RSSBytes = stats.RSSBytes
					d.Status = stats.Status
				}
			} else if !cs.Daemon.External {
				d.Status = "starting"
				if cs.Daemon.Error != "" {
					d.Status = "error"
					d.Error = cs.Daemon.Error
				}
			} else if cs.Daemon.Addr != "" {
				// External daemon: probe reachability with a short-timeout dial.
				conn, err := net.DialTimeout("tcp", cs.Daemon.Addr, 300*time.Millisecond)
				if err != nil {
					d.Status = "unreachable"
				} else {
					conn.Close() //nolint:errcheck
					d.Status = "connected"
				}
			}
		}
		daemons = append(daemons, d)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(daemons)
}

// daemonGroupKey identifies the daemon a channel uses when several channels can
// share it, or returns "" when the channel's entry is its own. A managed daemon
// is shared by every channel with the same type and ID (such as one Signal
// number); any other subprocess is shared by PID.
func daemonGroupKey(cs channels.ChannelStatus) string {
	switch {
	case cs.Daemon == nil:
		return ""
	case !cs.Daemon.External:
		return "managed:" + cs.Type + ":" + cs.ID
	case cs.Daemon.PID > 0:
		return fmt.Sprintf("pid:%d", cs.Daemon.PID)
	}
	return ""
}

// daemonLogsHandler handles GET /api/daemons/logs?key=<channel-key>.
// Streams raw stdout/stderr lines from the managed subprocess via SSE.
// Each event's data field is a JSON-encoded string (the raw log line).
func (s *Server) daemonLogsHandler(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}

	history, live, unsub, ok := s.daemonChannels.SubscribeLogs(key)
	if !ok {
		http.Error(w, "daemon not found", http.StatusNotFound)
		return
	}
	defer unsub()

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	send := func(line string) {
		data, _ := json.Marshal(line)
		fmt.Fprintf(w, "data: %s\n\n", data) //nolint:errcheck
		flusher.Flush()
	}

	for _, line := range history {
		send(line)
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case line, ok := <-live:
			if !ok {
				return
			}
			send(line)
		}
	}
}

type daemonRestartRequest struct {
	Key string `json:"key"`
}

// daemonRestartHandler handles POST /api/daemons/restart.
func (s *Server) daemonRestartHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req daemonRestartRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if req.Key == "" {
		http.Error(w, "missing key", http.StatusBadRequest)
		return
	}

	if req.Key == "aviary" {
		// The same safe restart as the gear menu's Restart: it checkpoints
		// running jobs and resumes them, shows the restart banner, and can be
		// canceled while it waits (#2751).
		st, err := s.requestRestart(r.Context(), saferestart.Request{})
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(st)
		return
	}

	if s.runCtx == nil || s.msgFn == nil {
		http.Error(w, "server runtime not initialized", http.StatusServiceUnavailable)
		return
	}

	var restartable bool
	for _, cs := range s.daemonChannels.List() {
		if cs.Key == req.Key {
			restartable = cs.Daemon != nil && !cs.Daemon.External
			break
		}
	}
	if !restartable {
		http.Error(w, "daemon not restartable", http.StatusBadRequest)
		return
	}

	if err := s.daemonChannels.Restart(s.runCtx, req.Key, s.msgFn); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "restarting"})
}

// fmtUptime formats a duration as a short human-readable string.
func fmtUptime(d time.Duration) string {
	d = d.Truncate(time.Second)
	if d < 0 {
		return "0s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh%dm", h, m)
}
