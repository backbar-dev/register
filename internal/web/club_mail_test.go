package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/backbar-dev/circuit/testkit"
)

func TestClubMailRoute(t *testing.T) {
	serve := func(h http.Handler, method, target string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, target, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	ordinary := fixture(t, nativeSite, func(d *Deps) {
		unprepared := *d
		unprepared.Config.PublicURL = demoOrigin
		if server, err := New(unprepared); err == nil || server != nil {
			t.Fatal("demo origin must refuse startup before serving club mail without a prepared database")
		}
	})
	unknown := serve(ordinary.handler, http.MethodGet, origin+"/not-a-route")
	ordinaryMail := serve(ordinary.handler, http.MethodGet, origin+"/club-mail.json?account=admin")
	if ordinaryMail.Code != unknown.Code || ordinaryMail.Body.String() != unknown.Body.String() {
		t.Fatalf("ordinary club mail response differs from an unknown path: got %d %q; unknown %d %q",
			ordinaryMail.Code, ordinaryMail.Body.String(), unknown.Code, unknown.Body.String())
	}

	preparedOrdinary := fixture(t, nativeSite, func(d *Deps) {
		demoDataset(t, generationAfter)(d)
		bound, err := d.Store.ForDemo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		d.Store = bound
		d.Config.PublicURL = origin
	})
	preparedUnknown := serve(preparedOrdinary.handler, http.MethodGet, origin+"/not-a-route")
	preparedMail := serve(preparedOrdinary.handler, http.MethodGet, origin+"/club-mail.json")
	if preparedMail.Code != preparedUnknown.Code || preparedMail.Body.String() != preparedUnknown.Body.String() {
		t.Fatalf("prepared store on an ordinary URL exposed club mail: got %d, unknown %d", preparedMail.Code, preparedUnknown.Code)
	}

	demo := fixture(t, nativeSite, demoDataset(t, generationAfter))
	plain := serve(demo.handler, http.MethodGet, demoOrigin+"/club-mail.json")
	queried := serve(demo.handler, http.MethodGet, demoOrigin+"/club-mail.json?account=admin&email=someone%40example.com")
	if plain.Code != http.StatusOK || queried.Code != http.StatusOK {
		t.Fatalf("demo mail GET returned %d and %d, want 200", plain.Code, queried.Code)
	}
	if got := plain.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := plain.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if plain.Body.String() != queried.Body.String() {
		t.Errorf("query changed the public list: plain %q, queried %q", plain.Body.String(), queried.Body.String())
	}
	var letters []clubLetter
	if err := json.Unmarshal(plain.Body.Bytes(), &letters); err != nil {
		t.Fatalf("demo mail response is not JSON: %v", err)
	}
	if letters == nil {
		t.Fatal("demo mail response should be a JSON array")
	}
	if post := serve(demo.handler, http.MethodPost, demoOrigin+"/club-mail.json"); post.Code != http.StatusMethodNotAllowed {
		t.Errorf("club mail POST returned %d, want 405", post.Code)
	}

	// The public shell has no account. Only a signed visit to the app
	// itself can select one of the two fictional inboxes.
	for _, want := range []string{"", "member", "admin"} {
		r := httptest.NewRequest(http.MethodHead, demoOrigin+"/assets", nil)
		r.Header.Set("X-Club-Inbox", "1")
		if want != "" {
			id := testkit.Identity{Email: want + "@example.com", Roles: []string{"user"}}
			if want == "admin" {
				id.Roles = append(id.Roles, AdminRole)
			}
			id.Sign(r)
			demo.signer.Sign(r)
		}
		response := httptest.NewRecorder()
		demo.handler.ServeHTTP(response, r)
		if got := response.Header().Get("X-Club-Inbox"); got != want {
			t.Fatalf("selected inbox %q, want %q (status %d)", got, want, response.Code)
		}
		if want != "" && (response.Code != http.StatusNoContent || response.Header().Get("Cache-Control") != "private, no-store" || response.Body.Len() != 0) {
			t.Fatalf("expected a private, empty HEAD for %s, got %d", want, response.Code)
		}
	}
}

func checkMailReset(t *testing.T, s *Server, reset func()) {
	t.Helper()
	get := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/club-mail.json", nil)
		w := httptest.NewRecorder()
		s.clubMail(w, r)
		return w
	}
	first := get()
	if first.Code != 200 || len(first.Body.Bytes()) <= 3 {
		t.Fatal("expected a populated inbox before reset")
	}
	deadline := s.clubInbox.until
	if next := get(); next.Body.String() != first.Body.String() || s.clubInbox.until != deadline || deadline.IsZero() {
		t.Fatal("second read did not reuse the current answer")
	}
	reset()
	if stale := get(); stale.Code != http.StatusServiceUnavailable || stale.Body.String() != "[]" || stale.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("warm inbox survived reset")
	}
}
