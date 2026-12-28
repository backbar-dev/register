package web

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/register/internal/store"
)

func TestLoanCorrection(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{zone: zone}
	for _, tc := range []struct{ day, field string }{
		{"2027-04-04", "due_choice"},
		{"2027-10-03", "due_time"},
		{"2027-02-30", "due_date"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader("due_date="+tc.day+"&due_time=02:30&notes=Rack+2&borrower=member@example.com"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			_, err := s.readTime(r, "due")
			if err == nil {
				t.Fatal("expected a correction")
			}
			form := s.loanCreateForm(store.Asset{})
			form.restore(r, err, err.Error())
			if form.Error != "" {
				t.Fatal("expected a field error")
			}
			for _, f := range form.Fields {
				if (f.Error != "") != (f.Name == tc.field) {
					t.Fatal(f.Name, f.Error)
				}
				if f.Value != posted(r, f.Name) {
					t.Fatal("lost", f.Name)
				}
			}
		})
	}
}

func TestLoanSuggestion(t *testing.T) {
	zone, err := time.LoadLocation("Australia/Melbourne")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{zone: zone}
	for _, tc := range []struct{ start, date, clock string }{
		{"2027-03-29 00:15", "2027-04-05", "00:15"},
		{"2027-09-26 23:45", "2027-10-03", "23:45"},
		{"2027-03-28 02:30", "2027-04-04", ""},
		{"2027-09-26 02:30", "2027-10-03", ""},
		{"2026-12-29 11:10", "2027-01-05", "11:10"},
	} {
		start, err := time.ParseInLocation("2006-01-02 15:04", tc.start, zone)
		if err != nil {
			t.Fatal(err)
		}
		for _, now := range []time.Time{start, start.UTC()} {
			v := formView{Fields: loanFields()}
			s.suggestLoanDue(&v, now)
			for _, f := range v.Fields {
				want := map[string]string{"due_date": tc.date, "due_time": tc.clock}[f.Name]
				if f.Value != want {
					t.Errorf("%v %s=%q, want %q", now, f.Name, f.Value, want)
				}
			}
		}
	}
}
