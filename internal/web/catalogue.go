package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/register/internal/config"
	"github.com/backbar-dev/register/internal/store"
)

type sessionChoice struct {
	URL  string
	Next string // Empty when all offered times are already reserved.
}

type catalogueView struct {
	FromKit                           bool
	Sizes                             []sizeChoice
	SessionLinks                      map[string]sessionChoice
	AllTaken                          bool
	Assets                            []store.Asset
	Categories, Locations             []store.Lookup
	Query, Category, Location, Status string
	Total                             int
	Paging                            paging
	Search                            string
}

// Keep a fixed return to the packing checklist, never a visitor-supplied URL.
func (s *Server) fromKit(r *http.Request) bool {
	if !s.site.ClubVisit {
		return false
	}
	id, ok := gateway.From(r.Context())
	if !ok || !id.HasRole("user") {
		return false
	}
	if r.Method == http.MethodPost {
		return posted(r, "via") == "kit"
	}
	return r.URL.Query().Get("via") == "kit"
}

func (s *Server) catalogue(w http.ResponseWriter, r *http.Request) {
	if s.store.DemoGeneration() != "" && r.URL.Query().Get("visit") == "ended" {
		s.demoVisitEnded(w, r, http.StatusOK)
		return
	}
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	// The search box can contain an edit that has not been submitted yet.
	// Keep the text on screen and give the result a normal, reusable URL.
	if r.URL.Query().Get("clear") == "filters" {
		target := "/assets"
		values := url.Values{}
		if q := boundedQuery(r, "q"); q != "" {
			values.Set("q", q)
		}
		if s.fromKit(r) {
			values.Set("via", "kit")
		}
		if len(values) > 0 {
			target += "?" + values.Encode()
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	v := s.site.catalogueResults(r, c)
	v.FromKit = s.fromKit(r)
	title := "Equipment catalogue"
	// "Reserve a dinghy" is an ordinary filtered catalogue. Offer the
	// same times as the detail page, without opening every boat first.
	if s.site.ClubVisit && s.cfg.PublicURL == config.DemoURL && s.store.DemoGeneration() != "" &&
		v.Category == "dinghy" && v.Status == "Available" {
		title = "Choose a dinghy"
		now := s.store.SailingNow(s.zone)
		v.SessionLinks = make(map[string]sessionChoice, len(v.Assets))
		anyOpen := false
		for _, a := range v.Assets {
			link := (assetView{Asset: a, Taken: takenSessionSnapshot(a, now)}).BookingURL()
			if link == "" {
				continue
			}
			choice := sessionChoice{URL: link}
			if slot, ok := a.NextFreeSession(now); ok {
				choice.Next = slot.String()
				anyOpen = true
			}
			v.SessionLinks[a.ID] = choice
		}
		// A partial page cannot tell us whether all matching boats are full.
		v.AllTaken = !anyOpen && v.Total > 0 && v.Total == len(v.SessionLinks)
	}
	s.render(w, r, http.StatusOK, "catalogue.html", title, v)
}

// A search with no matches still belongs to the chooser. Its controls stay open.
func (v view) DinghyChoice() bool {
	c, ok := v.Data.(catalogueView)
	return ok && c.SessionLinks != nil
}

var aidSizes = []struct{ name, short string }{
	{"Small", "S"}, {"Medium", "M"}, {"Large", "L"}, {"Extra large", "XL"},
}

type sizeChoice struct {
	Label, Short, URL string
	Selected          bool
}

// Use normal search URLs so that filters, detail links and the checklist
// keep the same route back. Changing size always starts on page one.
func aidChoices(r *http.Request, query string) ([]sizeChoice, string) {
	var selected string
	for _, size := range aidSizes {
		if strings.EqualFold(query, size.name+" buoyancy aid") {
			selected = size.name
		}
	}
	if selected == "" && !strings.EqualFold(query, "buoyancy") && !strings.EqualFold(query, "buoyancy aid") {
		return nil, ""
	}
	q := resultFilters(r)
	q.Set("q", "buoyancy")
	choices := []sizeChoice{{"All sizes", "All sizes", "/assets?" + q.Encode(), selected == ""}}
	for _, size := range aidSizes {
		q.Set("q", size.name+" buoyancy aid")
		choices = append(choices, sizeChoice{size.name, size.short, "/assets?" + q.Encode(), selected == size.name})
	}
	return choices, selected
}

// Preserve the ordinary search first. If it misses, look for complete
// references in the supplied text using the same filtered catalogue.
func (site Site) catalogueResults(r *http.Request, c store.Catalogue) catalogueView {
	v := catalogueView{Categories: c.Categories, Locations: c.Locations, Query: boundedQuery(r, "q"),
		Category: boundedQuery(r, "category"), Location: boundedQuery(r, "location"), Status: boundedQuery(r, "status")}
	page := pageNumber(r)
	v.Search = resultQuery(r, page)
	start := (page - 1) * store.PageSize
	needle := strings.ToLower(v.Query)
	collect := func(matches func(store.Asset) bool) {
		for _, a := range c.Assets {
			if v.Category != "" && a.CategoryID != v.Category ||
				v.Location != "" && a.LocationID != v.Location ||
				v.Status != "" && a.Status() != v.Status ||
				!matches(a) {
				continue
			}
			if v.Total >= start && len(v.Assets) < store.PageSize {
				v.Assets = append(v.Assets, a)
			}
			v.Total++
		}
	}
	var size string
	if site.ClubVisit {
		v.Sizes, size = aidChoices(r, v.Query)
	}
	collect(func(a store.Asset) bool {
		// A size choice is exact. "Large" must not also select "Extra large".
		if size != "" {
			// An added item can give its size in the name. Never infer
			// it from an administrator's free-form notes.
			return aidSize(a) == size || strings.EqualFold(a.Name, v.Query) ||
				strings.EqualFold(numberedSeries(a.Name), v.Query)
		}
		return needle == "" || strings.Contains(strings.ToLower(a.Code+" "+a.Name+" "+a.Category+" "+a.Location), needle)
	})
	if size == "" && v.Total == 0 && needle != "" {
		text := referenceWords(needle)
		collect(func(a store.Asset) bool { return a.Code != "" && strings.Contains(text, referenceWords(a.Code)) })
		// A filtered or unknown club code must not lead to a different named item.
		if !strings.Contains(text, " sbsc-") {
			collect(func(a store.Asset) bool {
				name := referenceWords(a.Name)
				return strings.Contains(strings.TrimSpace(name), " ") && strings.Contains(text, name)
			})
		}
	}
	v.Paging = pageLinks(r, page, start+store.PageSize < v.Total)
	return v
}

func referenceWords(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
	return " " + strings.Join(words, " ") + " "
}

func (v catalogueView) DetailURL(id string) string {
	// A direct visit from a printed label has no result row to return to.
	if v.Search == "" {
		return assetPath(id) + withOrigin("", id)
	}
	return assetPath(id) + v.Search
}

// Keep all Catalogue links on a detail page in sync, including the mobile tab.
func (v view) CatalogueURL() string {
	switch detail := v.Data.(type) {
	case formView:
		return "/assets" + detail.KitSearch
	case faultDetail:
		return "/assets" + detail.KitSearch
	case assetView:
		if detail.ReturnID != "" {
			return "/assets" + detail.Search + "#item-" + detail.ReturnID
		}
		return "/assets" + detail.Search
	}
	return "/assets"
}

type assetView struct {
	Damage       []store.Fault
	FromKit      bool
	Alternatives []store.Asset
	Search       string
	ReturnID     string
	Taken        string
	Full         bool
	Asset        store.Asset
	Error        string
}

func withOrigin(search, id string) string {
	if id == "" {
		return search
	}
	if search == "" {
		return "?from=" + url.QueryEscape(id)
	}
	return search + "&from=" + url.QueryEscape(id)
}

func (v assetView) AlternativeURL(id string) string {
	return assetPath(id) + withOrigin(v.Search, v.ReturnID)
}

// BookingURL carries only immutable seeded dinghies to Bookings. It
// deliberately excludes other equipment and locally added IDs.
func (v assetView) BookingURL() string {
	a := v.Asset
	if !a.SailingDinghy() || a.Status() != "Available" {
		return ""
	}
	bookingURL := "https://bookings.demo.backbar.run/bookings?dinghy=" + url.QueryEscape(a.ID)
	if v.Taken != "" {
		bookingURL += "&taken=" + url.QueryEscape(v.Taken)
	}
	return bookingURL
}

// Only the eight possible weekend sessions in the rolling fortnight
// can enter the snapshot. Sort by start time (M comes before A).
func takenSessionSnapshot(a store.Asset, now time.Time) string {
	var times []time.Time
	for _, slot := range a.Reserved {
		if slot.Boat == a.ID && slot.Offered(now) {
			start, _, _ := slot.Times(now.Location())
			times = append(times, start)
		}
	}
	slices.SortFunc(times, time.Time.Compare)
	var parts []string
	for _, start := range slices.Compact(times) {
		session := "M"
		if start.Hour() >= 12 {
			session = "A"
		}
		parts = append(parts, start.Format("20060102")+session)
	}
	return strings.Join(parts, "-")
}

func (s *Server) demoBookingURL(a store.Asset) string {
	if s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" || !a.SailingDinghy() {
		return ""
	}
	// The review offers another time only if there is one to choose.
	now := s.store.SailingNow(s.zone)
	if _, open := a.NextFreeSession(now); !open {
		return ""
	}
	return (assetView{Asset: a, Taken: takenSessionSnapshot(a, now)}).BookingURL()
}

// Keep the row the member came from, even when trying a replacement.
func (v assetView) ReportSearch() string {
	if v.Search != "" && v.ReturnID == v.Asset.ID {
		return v.Search
	}
	return withOrigin(v.Search, v.ReturnID)
}

// Use the same form and limits as the standalone page.
func (v assetView) DamageForm(site Site) formView {
	var search string
	if v.FromKit {
		search = v.ReportSearch()
	}
	f := site.faultForm(v.Asset, search)
	f.InDialog = true
	return f
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	if a, items, ok := s.assetCatalogue(w, r); ok {
		if s.site.ClubVisit && a.SailingDinghy() {
			a.Notes = strings.TrimSuffix(a.Notes, " Bookable by assessed members.")
		}
		v := assetView{Asset: a, Search: resultQuery(r, pageNumber(r)), FromKit: s.fromKit(r)}
		reports, ok := s.visible(w, r, "faults")
		if !ok {
			return
		}
		repairs, ok := s.visible(w, r, "fault_repairs")
		if !ok {
			return
		}
		damage, err := s.store.DamageForAsset(r.Context(), reports, repairs, a.ID)
		if err != nil {
			s.refuse(w, r, err)
			return
		}
		v.Damage = damage
		if s.cfg.PublicURL == config.DemoURL && s.store.DemoGeneration() != "" && a.SailingDinghy() {
			now := s.store.SailingNow(s.zone)
			v.Taken = takenSessionSnapshot(a, now)
			_, open := a.NextFreeSession(now)
			v.Full = !open
		}
		if v.FromKit {
			// A member may need a replacement before a reported fault is assessed.
			v.Alternatives = otherAvailable(a, items)
		} else {
			v.Alternatives = alternatives(a, items)
		}
		// An available alternative may be outside the original filters.
		// Link back to the row the member opened, while it is still on that page.
		from := boundedQuery(r, "from")
		if from == "" && v.Search != "" {
			from = a.ID
		}
		if from != "" {
			for _, row := range s.site.catalogueResults(r, store.Catalogue{Assets: items}).Assets {
				if row.ID == from {
					v.ReturnID = row.ID
					break
				}
			}
		}
		s.render(w, r, http.StatusOK, "asset.html", a.Name, v)
	}
}

func numberedSeries(name string) string {
	base := strings.TrimRight(name, "0123456789")
	if len(base) == len(name) || !strings.HasSuffix(base, " ") {
		return ""
	}
	return strings.TrimSpace(base)
}

// Only the original catalogue uses a fixed size at the start of the note.
func aidSize(a store.Asset) string {
	if a.Baseline && strings.EqualFold(numberedSeries(a.Name), "Buoyancy aid") {
		size, _, _ := strings.Cut(a.Notes, ".")
		for _, known := range aidSizes {
			if known.name == size {
				return size
			}
		}
	}
	return ""
}

// Category alone would mix radios with buoyancy aids and single-handed
// with two-person dinghies. Never suggest an aid of unknown size.
func equipmentSeries(a store.Asset) string {
	series := numberedSeries(a.Name)
	if strings.EqualFold(series, "Buoyancy aid") {
		if size := aidSize(a); size != "" {
			return series + " · " + size
		}
		return ""
	}
	return series
}

// Reuse the catalogue snapshot in code order, preferring the same location.
func alternatives(a store.Asset, items []store.Asset) []store.Asset {
	if a.AvailableForLoan() {
		return nil
	}
	return otherAvailable(a, items)
}

func otherAvailable(a store.Asset, items []store.Asset) []store.Asset {
	return matchingEquipment(a, items, store.Asset.AvailableForLoan)
}

func matchingEquipment(a store.Asset, items []store.Asset, available func(store.Asset) bool) []store.Asset {
	series := equipmentSeries(a)
	if series == "" {
		return nil
	}
	var matches []store.Asset
	for _, near := range []bool{true, false} {
		for _, item := range items {
			if item.ID == a.ID || item.CategoryID != a.CategoryID || !available(item) {
				continue
			}
			sameLocation := item.LocationID == a.LocationID
			if sameLocation != near || equipmentSeries(item) != series {
				continue
			}
			matches = append(matches, item)
			if len(matches) == 3 {
				return matches
			}
		}
	}
	return matches
}

func (s *Server) assetRegistration(c store.Catalogue) formView {
	return formView{Heading: "Add equipment", Action: "/admin/assets/register", Button: "Add equipment",
		Back: "/admin", PhotoLimit: s.site.photoLimit(), Fields: []field{
			formField("code", "Asset identifier", "text", 18, true),
			formField("name", "Equipment name", "text", 100, true),
			selectField("category", "Category", c.Categories),
			selectField("location", "Location", c.Locations),
			selectField("condition", "Condition", conditions),
			formField("notes", "Equipment notes", "textarea", 600, false),
		},
		Help: "Use the club’s identifier format, for example SBSC-DGY-015. Equipment notes are visible to members in this workspace.",
	}
}

func (s *Server) registerForm(w http.ResponseWriter, r *http.Request) {
	if c, ok := s.loadCatalogue(w, r); ok {
		s.showForm(w, r, s.assetRegistration(c), nil)
	}
}

func (s *Server) registerAsset(w http.ResponseWriter, r *http.Request) {
	g, ok := s.create(w, r, "assets")
	if !ok {
		return
	}
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	a := store.Asset{Code: posted(r, "code"), Name: posted(r, "name"), CategoryID: posted(r, "category"),
		LocationID: posted(r, "location"), Condition: posted(r, "condition"), Notes: posted(r, "notes")}
	photo, err := s.submittedPhoto(r)
	if err != nil {
		s.showForm(w, r, s.assetRegistration(c), err)
		return
	}
	id, err := s.store.RegisterAsset(r.Context(), g, c, a, photo)
	if err != nil {
		s.showForm(w, r, s.assetRegistration(c), err)
		return
	}
	http.Redirect(w, r, assetPath(id), http.StatusSeeOther)
}

func (s *Server) retireAsset(w http.ResponseWriter, r *http.Request) {
	a, items, ok := s.assetCatalogue(w, r)
	if !ok {
		return
	}
	var g ownership.Grant
	if a.Baseline {
		g, ok = s.create(w, r, "assets")
	} else {
		g, ok = s.check(w, r, "assets", ownership.Edit)
	}
	if !ok {
		return
	}
	if err := s.store.RetireAsset(r.Context(), g, a); err != nil {
		if message, ok := err.(store.Sentence); ok {
			s.render(w, r, http.StatusUnprocessableEntity, "asset.html", a.Name, assetView{Asset: a, Alternatives: alternatives(a, items), Error: message.Error()})
		} else {
			s.refuse(w, r, err)
		}
		return
	}
	http.Redirect(w, r, assetPath(a.ID), http.StatusSeeOther)
}

type lookupView struct {
	Title, Path, Singular, Error, EditID, Typed string
	List                                        []store.Lookup
	Manage                                      bool
}

func lookupSettings(c store.Catalogue, kind store.LookupKind, manage bool) lookupView {
	v := lookupView{Title: "Categories", Path: "/categories", Singular: "category", List: c.Categories}
	if kind == store.Location {
		v = lookupView{Title: "Locations", Path: "/locations", Singular: "location", List: c.Locations}
	}
	v.Manage = manage
	if manage {
		v.Path = "/admin" + v.Path
	}
	return v
}

func (s *Server) showLookups(w http.ResponseWriter, r *http.Request, kind store.LookupKind, manage bool) {
	if c, ok := s.loadCatalogue(w, r); ok {
		v := lookupSettings(c, kind, manage)
		s.render(w, r, http.StatusOK, "lookups.html", v.Title, v)
	}
}

func (s *Server) categories(w http.ResponseWriter, r *http.Request) {
	s.showLookups(w, r, store.Category, false)
}
func (s *Server) locations(w http.ResponseWriter, r *http.Request) {
	s.showLookups(w, r, store.Location, false)
}
func (s *Server) manageCategories(w http.ResponseWriter, r *http.Request) {
	s.showLookups(w, r, store.Category, true)
}
func (s *Server) manageLocations(w http.ResponseWriter, r *http.Request) {
	s.showLookups(w, r, store.Location, true)
}
func (s *Server) addCategory(w http.ResponseWriter, r *http.Request) {
	s.saveLookup(w, r, store.Category)
}
func (s *Server) editCategory(w http.ResponseWriter, r *http.Request) {
	s.saveLookup(w, r, store.Category)
}
func (s *Server) addLocation(w http.ResponseWriter, r *http.Request) {
	s.saveLookup(w, r, store.Location)
}
func (s *Server) editLocation(w http.ResponseWriter, r *http.Request) {
	s.saveLookup(w, r, store.Location)
}

func (s *Server) saveLookup(w http.ResponseWriter, r *http.Request, kind store.LookupKind) {
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	v := lookupSettings(c, kind, true)
	item := store.Lookup{}
	id := r.PathValue("id")
	if id != "" {
		for _, entry := range v.List {
			if entry.ID == id {
				item = entry
				break
			}
		}
		if item.ID == "" {
			s.notFound(w, r)
			return
		}
	}
	var g ownership.Grant
	if item.ID == "" || item.Baseline {
		g, ok = s.create(w, r, string(kind))
	} else {
		g, ok = s.check(w, r, string(kind), ownership.Edit)
	}
	if !ok {
		return
	}
	name := posted(r, "name")
	if err := s.store.SaveLookup(r.Context(), kind, g, item, v.List, name); err != nil {
		if message, ok := err.(store.Sentence); ok {
			v.Error, v.EditID, v.Typed = message.Error(), id, name
			s.render(w, r, http.StatusUnprocessableEntity, "lookups.html", v.Title, v)
		} else {
			s.refuse(w, r, err)
		}
		return
	}
	http.Redirect(w, r, v.Path, http.StatusSeeOther)
}

func (s *Server) assetPhoto(w http.ResponseWriter, r *http.Request) {
	g, ok := s.check(w, r, "assets", ownership.Read)
	if !ok {
		return
	}
	photo, err := s.store.AssetPhoto(r.Context(), g)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(photo)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(photo)
}

// boatDrawing identifies the workshop illustration, not the condition or capacity
// of an individual item. A new dinghy has no recorded crew size.
func boatDrawing(a store.Asset) string {
	switch a.CategoryID {
	case "shore":
		if a.Baseline {
			switch a.Code {
			case "SBSC-TRL-001", "SBSC-TRL-002", "SBSC-TRL-003":
				return "trolley"
			}
		}
	case "keelboat", "rescue":
		return a.CategoryID
	case "dinghy":
		if a.Baseline {
			return trainingFleet(a.Code)
		}
		return "dinghy"
	}
	return ""
}

// Only the ten original boats have a known type and fleet number.
func trainingFleet(code string) string {
	switch code {
	case "SBSC-DGY-001", "SBSC-DGY-002", "SBSC-DGY-003", "SBSC-DGY-004", "SBSC-DGY-005", "SBSC-DGY-006":
		return "single"
	case "SBSC-DGY-011", "SBSC-DGY-012", "SBSC-DGY-013", "SBSC-DGY-014":
		return "double"
	}
	return "dinghy"
}
