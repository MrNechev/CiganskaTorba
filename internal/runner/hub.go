package runner

import "sync"

// Event is something that happened to a job, streamed to SSE clients.
type Event struct {
	Type   string `json:"type"`             // log | status | progress | file | warn | end
	JobID  int64  `json:"job_id"`           // always set
	Offset int64  `json:"offset,omitempty"` // log: byte offset of Data in the log file
	Data   any    `json:"data,omitempty"`
}

// LogChunk is the payload of a log event.
type LogChunk struct {
	Offset int64  `json:"o"`
	Text   string `json:"d"`
}

// Progress is the payload of a progress event.
type Progress struct {
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Label string `json:"label"`
}

// Hub fans job events out to subscribers. A subscriber that cannot keep up is
// dropped (its channel is closed); SSE clients then reconnect and catch up
// from the log file.
type Hub struct {
	mu     sync.Mutex
	jobs   map[int64]map[chan Event]struct{}
	global map[chan Event]struct{}
}

// NewHub creates a hub.
func NewHub() *Hub {
	return &Hub{jobs: map[int64]map[chan Event]struct{}{}, global: map[chan Event]struct{}{}}
}

const subBuffer = 1024

// Subscribe returns a channel of events for one job.
func (h *Hub) Subscribe(jobID int64) (<-chan Event, func()) {
	ch := make(chan Event, subBuffer)
	h.mu.Lock()
	if h.jobs[jobID] == nil {
		h.jobs[jobID] = map[chan Event]struct{}{}
	}
	h.jobs[jobID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if subs := h.jobs[jobID]; subs != nil {
			if _, ok := subs[ch]; ok {
				delete(subs, ch)
				close(ch)
			}
			if len(subs) == 0 {
				delete(h.jobs, jobID)
			}
		}
	}
}

// SubscribeAll returns a channel of status/progress events for every job.
func (h *Hub) SubscribeAll() (<-chan Event, func()) {
	ch := make(chan Event, 256)
	h.mu.Lock()
	h.global[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.global[ch]; ok {
			delete(h.global, ch)
			close(ch)
		}
	}
}

// Publish sends ev to the job's subscribers (and, for non-log events, to
// global subscribers).
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.jobs[ev.JobID] {
		select {
		case ch <- ev:
		default:
			delete(h.jobs[ev.JobID], ch)
			close(ch)
		}
	}
	if ev.Type == "log" || ev.Type == "file" {
		return
	}
	for ch := range h.global {
		select {
		case ch <- ev:
		default:
			// Global listeners only need the latest state; drop the event.
		}
	}
}
