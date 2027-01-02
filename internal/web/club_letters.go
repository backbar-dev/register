package web

import (
	"context"

	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/register/internal/config"
)

var (
	clubMailLoans     = ownership.Unrestricted("loans", "Public South Bay demo mail lists loan and return references for the two fictional accounts without names or notes.")
	clubMailFaults    = ownership.Unrestricted("faults", "Public South Bay demo mail lists damage report references for the two fictional accounts without details or photos.")
	clubMailRepairs   = ownership.Unrestricted("fault_repairs", "South Bay demo mail shows when the club recorded a repair for a fictional account’s damage report. No maintenance ID or findings.")
	clubMailEquipment = ownership.Unrestricted("baseline_assets", "South Bay demo mail uses only the immutable original equipment names and codes.")
)

func (s *Server) clubLetters(ctx context.Context) ([]clubLetter, error) {
	if s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return nil, nil
	}
	events, err := s.store.ClubLetters(ctx, clubMailLoans.Scope(), clubMailFaults.Scope(), clubMailRepairs.Scope(), clubMailEquipment.Scope())
	if err != nil {
		return nil, err
	}
	letters := make([]clubLetter, 0, len(events))
	for _, e := range events {
		name := e.EquipmentName
		if name == "" {
			name = "Club equipment"
		} else if e.EquipmentCode != "" {
			name += " (" + e.EquipmentCode + ")"
		}
		l := clubLetter{Account: e.Account, Kind: e.Kind, Record: e.Record, At: e.At.UnixMilli()}
		switch e.Kind {
		case "loan":
			l.Subject = "Loan recorded · " + name
			l.Body = "The club recorded this loan. Open the loan to check the due date and see whether the equipment has come back."
		case "returned":
			l.Subject = "Returned · " + name
			l.Body = "The club recorded the return. You can check the dates in the completed loan."
		case "repaired":
			// All deployed readers already open this report by its damage key.
			l.Kind = "damage"
			l.Subject = "Repair recorded · " + name
			l.Body = "The club has recorded a repair for this damage. Open the report to see when the club recorded the repair."
		case "damage":
			l.Subject = "Damage reported · " + name
			l.Body = "The damage report is in the equipment register. Open the report to see what needs attention."
		}
		letters = append(letters, l)
	}
	return letters, nil
}

// Club-wide sailing notices are about a slot, never a person's booking.
// They disappear on cancellation or at the start of the session, when the
// three-value review link stops working. At is the advertised sailing time.
func (s *Server) sailingNotices(ctx context.Context) ([]clubLetter, error) {
	if s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return nil, nil
	}
	slots, err := s.own.Visible(ctx, "reserved_sessions")
	if err != nil {
		return nil, err
	}
	now := s.store.SailingNow(s.zone)
	sessions, err := s.store.ReservedSessions(ctx, slots, now, true)
	if err != nil {
		return nil, err
	}
	var notices []clubLetter
	for _, slot := range sessions {
		if !slot.Offered(now) {
			continue
		}
		var name string
		switch trainingFleet(slot.Boat) {
		case "single":
			name = "Single-handed training dinghy "
		case "double":
			name = "Two-person training dinghy "
		default:
			continue
		}
		name += slot.Boat[len(slot.Boat)-1:]
		start, end, _ := slot.Times(s.zone)
		notices = append(notices, clubLetter{
			Account: "club", Kind: "reserved", Record: slot.Boat + "/" + slot.Day + "/" + slot.Session,
			At: start.UnixMilli(), Subject: "Club reservation · " + name,
			Body: start.Format("Monday 2 January, 3.04 pm") + " to " + end.Format("3.04 pm") +
				" Melbourne time. Check this session in Register. Only the account that reserved it can cancel.",
		})
	}
	return notices, nil
}
