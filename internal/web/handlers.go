package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/wallclock"

	"github.com/backbar-dev/register/internal/store"
)

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "home.html", "", nil)
}

func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "privacy.html", "Privacy", nil)
}

// refuse gives the same reply for a missing record and a record out of reach.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrDemoVisitEnded) {
		s.demoVisitEnded(w, r, http.StatusConflict)
		return
	}
	if errors.Is(err, ownership.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.fail(w, r, err)
}

func (s *Server) check(w http.ResponseWriter, r *http.Request, table string, action ownership.Action) (ownership.Grant, bool) {
	g, err := s.own.Check(r.Context(), table, r.PathValue("id"), action)
	if err != nil {
		s.refuse(w, r, err)
	}
	return g, err == nil
}

func (s *Server) create(w http.ResponseWriter, r *http.Request, table string) (ownership.Grant, bool) {
	g, err := s.own.Create(r.Context(), table)
	if err != nil {
		s.refuse(w, r, err)
	}
	return g, err == nil
}

func (s *Server) visible(w http.ResponseWriter, r *http.Request, table string) (ownership.Scope, bool) {
	scope, err := s.own.Visible(r.Context(), table)
	if err != nil {
		s.refuse(w, r, err)
	}
	return scope, err == nil
}

var recordReference = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)

// switchReturn follows a narrowly scoped record hint only in the current
// demonstration visit and after the reader's ordinary ownership check.
func (s *Server) switchReturn(w http.ResponseWriter, r *http.Request, table string, target func(string) string) bool {
	if !s.site.ClubVisit || s.store.DemoGeneration() == "" {
		return false
	}
	query := r.URL.Query()
	ids, visits := query["returning"], query["visit"]
	if len(ids) != 1 || len(visits) != 1 || visits[0] != s.store.DemoGeneration() || !recordReference.MatchString(ids[0]) {
		return false
	}
	if err := s.store.CheckDemoGeneration(r.Context()); err != nil {
		if errors.Is(err, store.ErrDemoVisitEnded) {
			return false
		}
		s.refuse(w, r, err)
		return true
	}
	if _, err := s.own.Check(r.Context(), table, ids[0], ownership.Read); err != nil {
		if errors.Is(err, ownership.ErrNotFound) || errors.Is(err, store.ErrDemoVisitEnded) {
			return false
		}
		s.refuse(w, r, err)
		return true
	}
	w.Header().Set("Cache-Control", "private, no-store")
	http.Redirect(w, r, target(ids[0]), http.StatusSeeOther)
	return true
}

func (s *Server) loadCatalogue(w http.ResponseWriter, r *http.Request) (store.Catalogue, bool) {
	var scopes store.CatalogueScopes
	for _, entry := range []struct {
		table string
		scope *ownership.Scope
	}{
		{"assets", &scopes.Assets}, {"availability", &scopes.Availability},
		{"equipment_condition", &scopes.EquipmentCondition},
		{"categories", &scopes.Categories}, {"locations", &scopes.Locations},
		{"baseline_assets", &scopes.BaselineAssets}, {"baseline_categories", &scopes.BaselineCategories},
		{"baseline_locations", &scopes.BaselineLocations},
	} {
		scope, ok := s.visible(w, r, entry.table)
		if !ok {
			return store.Catalogue{}, false
		}
		*entry.scope = scope
	}
	c, err := s.store.Catalogue(r.Context(), scopes)
	if err == nil && s.store.DemoGeneration() != "" {
		slots, ok := s.visible(w, r, "reserved_sessions")
		if !ok {
			return store.Catalogue{}, false
		}
		err = s.store.MarkReserved(r.Context(), slots, c.Assets, s.zone)
	}
	if err != nil {
		s.refuse(w, r, err)
	}
	return c, err == nil
}

func (s *Server) loadAsset(w http.ResponseWriter, r *http.Request) (store.Asset, bool) {
	a, _, ok := s.assetCatalogue(w, r)
	return a, ok
}

func (s *Server) assetCatalogue(w http.ResponseWriter, r *http.Request) (store.Asset, []store.Asset, bool) {
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return store.Asset{}, nil, false
	}
	a, err := c.Asset(r.PathValue("id"))
	if err != nil {
		s.refuse(w, r, err)
	}
	return a, c.Assets, err == nil
}

type fieldError struct {
	name string
	store.Sentence
}

func (e fieldError) Unwrap() error { return e.Sentence }

type field struct {
	Error                    string
	Name, Label, Type, Value string
	Limit                    int
	Required                 bool
	Options                  []store.Lookup
}

type formView struct {
	DamageMatch                                                      string
	InspectionCheck                                                  string
	LoanAssetID, LoanRevision                                        string
	LoanConflict                                                     bool
	LoanAlternatives                                                 []store.Asset
	InDialog, DamageReport, ReattachPhoto                            bool
	KitSearch                                                        string
	Heading, AssetName, AssetCode, Action, Button, Back, Error, Help string
	Fields                                                           []field
	PhotoLimit                                                       int
}

func formField(name, label, kind string, limit int, required bool) field {
	return field{Name: name, Label: label, Type: kind, Limit: limit, Required: required}
}

func selectField(name, label string, options []store.Lookup) field {
	return field{Name: name, Label: label, Type: "select", Required: true, Options: options}
}

func formForAsset(a store.Asset, title, action, button, back string, fields ...field) formView {
	return formView{Heading: title, AssetName: a.Name, AssetCode: a.Code, Action: action, Button: button, Back: back, Fields: fields}
}

func namesAsOptions(names ...string) []store.Lookup {
	out := make([]store.Lookup, len(names))
	for i, name := range names {
		out[i] = store.Lookup{ID: name, Name: name}
	}
	return out
}

var conditions = namesAsOptions("Good", "Fair", "Needs attention")
var inspectionKinds = namesAsOptions("Inspection", "Maintenance")

func (v *formView) set(name, value string) {
	for i := range v.Fields {
		if v.Fields[i].Name == name {
			v.Fields[i].Value = value
			return
		}
	}
}

func (v *formView) restore(r *http.Request, err error, message string) {
	var issue fieldError
	if errors.Is(err, store.ErrLoanDue) {
		issue.name = "due_date"
	} else {
		errors.As(err, &issue)
	}
	v.Error = message
	if v.PhotoLimit > 0 {
		v.ReattachPhoto = needsPhoto(r) || (r.MultipartForm != nil && len(r.MultipartForm.File["photo"]) > 0)
	}
	if v.LoanAssetID != "" && !v.LoanConflict {
		// A correction cannot turn an old form into a new checkout.
		v.LoanRevision = posted(r, "loan_revision")
	}
	for i := range v.Fields {
		f := &v.Fields[i]
		f.Value = posted(r, f.Name)
		if f.Name == issue.name {
			f.Error = message
			v.Error = ""
		}
	}
}

func posted(r *http.Request, name string) string {
	return r.PostFormValue(name)
}

func (s *Server) showForm(w http.ResponseWriter, r *http.Request, v formView, err error) {
	status := http.StatusOK
	if err != nil {
		var sentence store.Sentence
		if !errors.As(err, &sentence) {
			s.refuse(w, r, err)
			return
		}
		v.restore(r, err, sentence.Error())
		status = http.StatusUnprocessableEntity
	}
	s.render(w, r, status, "form.html", v.Heading, v)
}

func (s *Server) readTime(r *http.Request, prefix string) (time.Time, error) {
	date, clock := posted(r, prefix+"_date"), posted(r, prefix+"_time")
	at, err := wallclock.Parse(s.zone, date, clock, wallclock.Refuse)
	if errors.Is(err, wallclock.ErrRepeated) {
		switch posted(r, prefix+"_choice") {
		case "earlier":
			at, err = wallclock.Parse(s.zone, date, clock, wallclock.Earlier)
		case "later":
			at, err = wallclock.Parse(s.zone, date, clock, wallclock.Later)
		}
	}
	switch {
	case err == nil:
		return at, nil
	case errors.Is(err, wallclock.ErrRepeated):
		return time.Time{}, fieldError{prefix + "_choice", "The clock goes back that day. Choose the first or second occurrence."}
	case errors.Is(err, wallclock.ErrSkipped):
		return time.Time{}, fieldError{prefix + "_time", "The clock skips this time in Melbourne. Choose another time."}
	}
	if _, dateErr := time.Parse(time.DateOnly, date); dateErr != nil {
		return time.Time{}, fieldError{prefix + "_date", "Enter a valid date."}
	}
	return time.Time{}, fieldError{prefix + "_time", "Enter a valid time."}
}

func dateFields(prefix, prefixLabel string) []field {
	return []field{
		formField(prefix+"_date", prefixLabel+" date", "date", 0, true),
		formField(prefix+"_time", prefixLabel+" time (Melbourne)", "time", 0, true),
		{Name: prefix + "_choice", Label: "Repeated time", Type: "select",
			Options: []store.Lookup{{ID: "", Name: "Only if time repeats"}, {ID: "earlier", Name: "First occurrence"}, {ID: "later", Name: "Second occurrence"}}},
	}
}

func (s *Server) setTime(v *formView, prefix string, at time.Time) {
	v.set(prefix+"_date", at.In(s.zone).Format(time.DateOnly))
	v.set(prefix+"_time", at.In(s.zone).Format("15:04"))
	t := at.In(s.zone)
	candidates := wallclock.Candidates(s.zone, t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute())
	if len(candidates) > 1 {
		occurrence := "earlier"
		if at.Equal(candidates[1]) {
			occurrence = "later"
		}
		v.set(prefix+"_choice", occurrence)
	}
}

type paging struct {
	Prev, Next string
}

func pageNumber(r *http.Request) int {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		return 1
	}
	return max(1, min(page, 41))
}

func resultFilters(r *http.Request) url.Values {
	q := url.Values{}
	if (r.URL.Path == "/assets" || strings.HasPrefix(r.URL.Path, "/assets/")) && r.URL.Query().Get("via") == "kit" {
		q.Set("via", "kit")
	}
	for _, key := range []string{"q", "category", "location", "status"} {
		if value := boundedQuery(r, key); value != "" {
			q.Set(key, value)
		}
	}
	return q
}

func resultQuery(r *http.Request, page int) string {
	return pageQuery(resultFilters(r), page)
}

func pageQuery(q url.Values, page int) string {
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func pageLinks(r *http.Request, page int, more bool) paging {
	link := func(index int) string {
		q := resultFilters(r)
		if item := boundedQuery(r, "equipment"); r.URL.Path == "/faults" && item != "" {
			q.Set("equipment", item)
		}
		q.Set("page", strconv.Itoa(index))
		return r.URL.Path + "?" + q.Encode()
	}
	var p paging
	if page > 1 {
		p.Prev = link(page - 1)
	}
	if more {
		p.Next = link(page + 1)
	}
	return p
}

func assetPath(id string) string      { return "/assets/" + url.PathEscape(id) }
func faultPath(id string) string      { return "/faults/" + url.PathEscape(id) }
func loanPath(id string) string       { return "/loans/" + url.PathEscape(id) }
func adminAssetPath(id string) string { return "/admin/assets/" + url.PathEscape(id) }
func historyPath(id string) string    { return "/admin/maintenance/" + url.PathEscape(id) }

func boundedQuery(r *http.Request, key string) string {
	v := strings.TrimSpace(r.URL.Query().Get(key))
	if len(v) > 160 || !utf8.ValidString(v) {
		return ""
	}
	return v
}

func (s *Server) assetForRecord(w http.ResponseWriter, r *http.Request, assetID string) (store.Asset, bool) {
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return store.Asset{}, false
	}
	a, err := c.Asset(assetID)
	if err != nil {
		s.refuse(w, r, fmt.Errorf("record asset: %w", err))
	}
	return a, err == nil
}
