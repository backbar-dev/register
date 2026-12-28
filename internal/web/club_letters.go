package web

import (
	"context"

	"github.com/backbar-dev/circuit/ownership"

	"github.com/backbar-dev/register/internal/config"
)

var (
	clubMailLoans     = ownership.Unrestricted("loans", "Public South Bay demo mail lists loan and return references for the two fictional accounts without names or notes.")
	clubMailFaults    = ownership.Unrestricted("faults", "Public South Bay demo mail lists damage report references for the two fictional accounts without details or photos.")
	clubMailEquipment = ownership.Unrestricted("baseline_assets", "South Bay demo mail uses only the immutable original equipment names and codes.")
)

func (s *Server) clubLetters(ctx context.Context) ([]clubLetter, error) {
	if s.cfg.PublicURL != config.DemoURL || s.store.DemoGeneration() == "" {
		return nil, nil
	}
	events, err := s.store.ClubLetters(ctx, clubMailLoans.Scope(), clubMailFaults.Scope(), clubMailEquipment.Scope())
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
		case "damage":
			l.Subject = "Damage reported · " + name
			l.Body = "The damage report is in the equipment register. Open the report to see what needs attention."
		}
		letters = append(letters, l)
	}
	return letters, nil
}
