package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/register/internal/store"
)

type sailingView struct {
	ID, Boat, Name, Day, Label, Session, Hours, Location, Condition, Unavailable string
	BookingURL                                                                   string
	DemoGeneration                                                               string
}

type reservationsView struct {
	Review                *sailingView
	Bookings              []sailingView
	Alternatives          []store.Asset
	Error, DemoGeneration string
	Cancelled             bool
}

// Both a POST and a return from Bookings show the same current reservation.
// Only a match in this account's list supplies its cancellation ID.
func (v reservationsView) Confirmed() bool {
	return v.Review != nil && v.Review.ID != "" && v.Review.Unavailable == ""
}

func (s *Server) sailing(a store.Asset, slot store.Slot) sailingView {
	start, end, _ := slot.Times(s.zone)
	return sailingView{
		Boat: a.ID, Name: a.Name, Location: a.Location, Condition: a.Condition, Day: slot.Day, Label: start.Format("Monday 2 January"), Session: slot.Session,
		Hours: start.Format("3.04 pm") + " to " + end.Format("3.04 pm") + " Melbourne time",
	}
}

// Only a known dinghy and a currently offered session can become a review.
// No text from a failed hand-off reaches the template.
func (s *Server) requestedSlot(fields url.Values, c store.Catalogue) (store.Slot, store.Asset, bool) {
	if len(fields["dinghy"]) != 1 || len(fields["day"]) != 1 || len(fields["session"]) != 1 {
		return store.Slot{}, store.Asset{}, false
	}
	slot := store.Slot{Boat: fields.Get("dinghy"), Day: fields.Get("day"), Session: fields.Get("session")}
	a, err := c.Asset(slot.Boat)
	return slot, a, err == nil && a.SailingDinghy() && slot.Offered(s.store.SailingNow(s.zone))
}

func (s *Server) reservations(w http.ResponseWriter, r *http.Request) {
	if s.store.DemoGeneration() == "" {
		s.notFound(w, r)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 3 || strings.ContainsAny(r.URL.RawQuery, "%+;") || strings.Count(r.URL.RawQuery, "&") != 2 {
		q = nil
	}
	s.showReservations(w, r, q, reservationsView{})
}

func (s *Server) showReservations(w http.ResponseWriter, r *http.Request, fields url.Values, v reservationsView) {
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	scope, ok := s.visible(w, r, "reservations")
	if !ok {
		return
	}
	rows, err := s.store.Reservations(r.Context(), scope)
	if err != nil {
		s.refuse(w, r, err)
		return
	}
	v.DemoGeneration = s.store.DemoGeneration()
	message := v.Error
	for _, row := range rows {
		a, err := c.Asset(row.Boat)
		if err != nil {
			s.refuse(w, r, err)
			return
		}
		item := s.sailing(a, row.Slot)
		item.ID, item.DemoGeneration = row.ID, v.DemoGeneration
		if a.Status() != "Available" {
			item.Unavailable = a.Status()
		}
		v.Bookings = append(v.Bookings, item)
	}
	if slot, a, ok := s.requestedSlot(fields, c); ok {
		review := s.sailing(a, slot)
		owned := slices.IndexFunc(rows, func(row store.Reservation) bool { return row.Slot == slot })
		switch {
		case message != "":
			review.Unavailable = message
			v.Error = ""
		case owned >= 0:
			review = v.Bookings[owned]
			if a.Status() != "Available" {
				review.Unavailable = "Your account has already reserved this session, but this dinghy can’t go out."
			} else {
				// The selected row and its one cancel form move up to the receipt.
				v.Bookings = slices.Delete(v.Bookings, owned, owned+1)
			}
		case a.Status() != "Available":
			review.Unavailable = string(store.ErrBoatUnavailable)
		case slices.Contains(a.Reserved, slot):
			review.Unavailable = string(store.ErrSlotUnavailable)
		}
		review.BookingURL = s.demoBookingURL(a)
		v.Review = &review
		// A loan needs a clear calendar. A reservation only needs the
		// selected session. The normal review checks again on arrival.
		v.Alternatives = matchingEquipment(a, c.Assets, func(other store.Asset) bool {
			when := store.Slot{Boat: other.ID, Day: slot.Day, Session: slot.Session}
			return other.SailingDinghy() && other.Status() == "Available" && !slices.Contains(other.Reserved, when)
		})
	}
	status := http.StatusOK
	if message != "" {
		status = http.StatusUnprocessableEntity
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == http.MethodPost && r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Retarget", "#reservation-panel")
	}
	if v.Cancelled {
		w.Header().Set("HX-Replace-Url", "/reservations")
	}
	title := "Dinghy reservations"
	if v.Confirmed() {
		title = "Your dinghy is reserved"
	}
	s.render(w, r, status, "reservations.html", title, v)
}

func (s *Server) reserve(w http.ResponseWriter, r *http.Request) {
	if s.store.DemoGeneration() == "" {
		s.notFound(w, r)
		return
	}
	// demoWrite has checked this form's generation. Never use URL values
	// for a write. Ignore unrelated fields, even a supplied owner.
	// The authenticated grant identifies the account.
	grant, ok := s.create(w, r, "reservations")
	if !ok {
		return
	}
	c, ok := s.loadCatalogue(w, r)
	if !ok {
		return
	}
	slot, _, valid := s.requestedSlot(r.PostForm, c)
	if !valid {
		s.showReservations(w, r, nil, reservationsView{Error: "Choose a dinghy and a future session in Bookings."})
		return
	}
	if err := s.store.Reserve(r.Context(), grant, slot, s.zone); err != nil {
		var problem store.Sentence
		if errors.As(err, &problem) {
			s.showReservations(w, r, r.PostForm, reservationsView{Error: problem.Error()})
			return
		}
		s.refuse(w, r, err)
		return
	}
	// Show the same session on the fresh, account-scoped list. The
	// selected values alone never establish who holds the reservation.
	if r.Header.Get("HX-Request") == "true" {
		s.showReservations(w, r, r.PostForm, reservationsView{})
		return
	}
	q := url.Values{"dinghy": {slot.Boat}, "day": {slot.Day}, "session": {slot.Session}}
	http.Redirect(w, r, "/reservations?"+q.Encode(), http.StatusSeeOther)
}

func (s *Server) cancelReservation(w http.ResponseWriter, r *http.Request) {
	if s.store.DemoGeneration() == "" {
		s.notFound(w, r)
		return
	}
	grant, ok := s.check(w, r, "reservations", ownership.Edit)
	if !ok {
		return
	}
	if err := s.store.CancelReservation(r.Context(), grant); err != nil {
		s.refuse(w, r, err)
		return
	}
	// Only a committed cancellation can produce a receipt. The shared
	// account may have changed elsewhere, so read the remaining list anew.
	if r.Header.Get("HX-Request") == "true" {
		s.showReservations(w, r, nil, reservationsView{Cancelled: true})
		return
	}
	http.Redirect(w, r, "/reservations", http.StatusSeeOther)
}
