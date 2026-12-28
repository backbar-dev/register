package web

import (
	"mime"
	"net/http"
)

const demoFormLimit = 64 << 10 // Circuit's default request cap.

// Inside Circuit's body cap, same-origin and access checks.
func (s *Server) demoWrite(next http.HandlerFunc) http.HandlerFunc {
	if s.store.DemoGeneration() == "" {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if s.currentDemoForm(w, r) {
			// Make the next mail read reflect this form submission immediately.
			defer s.clubInbox.clear()
			next(w, r)
		}
	}
}

func (s *Server) currentDemoForm(w http.ResponseWriter, r *http.Request) bool {
	generation := s.store.DemoGeneration()
	if generation == "" || (hasDemoGeneration(r, generation) && s.store.CheckDemoGeneration(r.Context()) == nil) {
		return true
	}
	s.demoVisitEnded(w, r, http.StatusConflict)
	return false
}

func hasDemoGeneration(r *http.Request, generation string) bool {
	const field = "demo_generation"
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var values []string
	switch ct {
	case "application/x-www-form-urlencoded":
		if r.ParseForm() != nil {
			return false
		}
		values = r.PostForm[field]
	case "multipart/form-data":
		if r.ParseMultipartForm(demoFormLimit) != nil || len(r.MultipartForm.File[field]) != 0 {
			return false
		}
		values = r.MultipartForm.Value[field]
	}
	return len(values) == 1 && values[0] == generation
}

func (s *Server) demoVisitEnded(w http.ResponseWriter, r *http.Request, status int) {
	// The old equipment number might no longer exist or belong to the
	// same item. Start again from the catalogue without reusing the ID.
	if status == http.StatusConflict && r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/assets?visit=ended")
	}
	w.Header().Set("Cache-Control", "private, no-store")
	s.render(w, r, status, "demo-visit-ended.html", "The club demo has restarted", nil)
}
