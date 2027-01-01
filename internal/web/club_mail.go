package web

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/backbar-dev/circuit/gateway"
)

// Club mail is an open, read-only list for the two fictional demo accounts.
// Account selects a view of the same public data. The items carry record
// identifiers rather than links and only application-written text.
type clubLetter struct {
	Account string `json:"account"`
	Kind    string `json:"kind"`
	Record  string `json:"record"`
	Comment string `json:"comment,omitempty"`
	At      int64  `json:"at"` // UTC milliseconds
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Sample  bool   `json:"sample"`
}

// A server is bound to one prepared store. Cache the finished public list,
// never a request or a visitor. Do not hold the lock while sending it.
type clubMailCache struct {
	mu       sync.Mutex
	body     []byte
	sessions bool
	until    time.Time
}

func (c *clubMailCache) clear() {
	c.mu.Lock()
	c.body = nil
	c.mu.Unlock()
}

func (s *Server) mailBody(ctx context.Context, sessions bool) []byte {
	c := &s.clubInbox
	c.mu.Lock()
	defer c.mu.Unlock()

	// A reset can happen inside the five-second window. On a hit, check
	// just the generation row. On a miss the list query checks it itself.
	if c.body != nil && c.sessions == sessions && time.Now().Before(c.until) {
		if s.store.CheckDemoGeneration(ctx) != nil {
			c.body = nil
		}
		return c.body
	}
	letters, err := s.clubLetters(ctx)
	if err != nil {
		return nil
	}
	if letters == nil {
		letters = []clubLetter{}
	}
	if sessions {
		sailing, err := s.sailingNotices(ctx)
		// The calendar and activity are separate reads. Never combine two visits.
		if err != nil || s.store.CheckDemoGeneration(ctx) != nil {
			return nil
		}
		letters = append(letters, sailing...)
	}
	data, err := json.Marshal(letters)
	if err != nil {
		return nil
	}
	c.sessions = sessions
	c.body = append(data, '\n')
	c.until = time.Now().Add(5 * time.Second)
	return c.body
}

func (s *Server) clubMail(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// Existing readers reject unknown event types. They continue to get
	// exactly the original list during a rolling upgrade or rollback.
	w.Header().Add("Vary", "X-Club-Sessions")
	data := s.mailBody(r.Context(), r.Header.Get("X-Club-Sessions") == "1")
	if data == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		data = []byte("[]")
	}
	_, _ = w.Write(data)
}

// A public or refusal page has no identity. Only the demo's existing
// user-gated landing handler can select an inbox for that page.
func withClubInbox(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.Header.Get("X-Club-Inbox") != "1" {
			next(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		if id, ok := gateway.From(r.Context()); ok && id.Email != "" && id.HasRole("user") {
			account := "member"
			if id.HasRole(AdminRole) {
				account = "admin"
			}
			w.Header().Set("X-Club-Inbox", account)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
