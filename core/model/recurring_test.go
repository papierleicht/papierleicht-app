package model

import "testing"

func TestRecurringDatesSurviveShortMonths(t *testing.T) {
	r := RecurringInvoice{Interval: "monthly", NextDate: "2027-01-31", PeriodStart: "2027-01-01", InvoiceDay: 31, PeriodDay: 1}
	want := []string{"2027-02-28", "2027-03-31", "2027-04-30"}
	for _, date := range want {
		var err error
		if r, err = r.Advance(); err != nil {
			t.Fatal(err)
		}
		if r.NextDate != date {
			t.Fatalf("next date %s, want %s", r.NextDate, date)
		}
	}
	if r.PeriodStart != "2027-04-01" {
		t.Fatalf("period start %s", r.PeriodStart)
	}
}

func TestRecurringPeriodEndsBeforeTheNextOne(t *testing.T) {
	for _, tt := range []struct{ interval, start, end string }{
		{"monthly", "2028-02-01", "2028-02-29"},
		{"quarterly", "2027-10-01", "2027-12-31"},
		{"half-yearly", "2027-07-01", "2027-12-31"},
		{"yearly", "2027-01-01", "2027-12-31"},
		{"weekly", "2027-03-01", "2027-03-07"},
		{"every-2-weeks", "2027-03-01", "2027-03-14"},
		{"every-4-weeks", "2027-03-01", "2027-03-28"},
		{"every-2-months", "2027-01-01", "2027-02-28"},
		{"every-2-months", "2027-11-01", "2027-12-31"},
	} {
		r, err := RecurringInvoice{Interval: tt.interval, NextDate: "2027-01-01", PeriodStart: tt.start, PeriodDay: 1}.Decorate()
		if err != nil {
			t.Fatal(err)
		}
		if r.PeriodEnd != tt.end {
			t.Fatalf("%s: period end %s, want %s", tt.interval, r.PeriodEnd, tt.end)
		}
	}
}

func TestRecurringStatus(t *testing.T) {
	base := RecurringInvoice{Interval: "monthly", NextDate: "2027-03-01", PeriodStart: "2027-02-01", PeriodDay: 1}
	ended := base
	ended.EndDate = "2027-02-15"
	paused := base
	paused.Paused = true
	for _, tt := range []struct {
		plan   RecurringInvoice
		status string
		due    bool
	}{{base, RecurringActive, true}, {ended, RecurringEnded, false}, {paused, RecurringPaused, false}} {
		r, err := tt.plan.Decorate()
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != tt.status || r.Due("2027-03-01") != tt.due {
			t.Fatalf("%+v: status %s, due %v", tt.plan, r.Status, r.Due("2027-03-01"))
		}
	}
	if base.Due("2027-02-28") {
		t.Fatal("due before its date")
	}
}

func TestRecurringDraftKeepsThePaymentTermAndNoIdentity(t *testing.T) {
	source := InvoiceDraft{ID: "inv-1", Number: "RE-2026-0001", Status: "paid", IssueDate: "2026-10-01", DueDate: "2026-10-31", DeliveryDate: "2026-10-01", PaymentReference: "RE-2026-0001", AdvancePayment: true, IssuerSnapshot: &Company{}, GeneratedXML: "<x/>", Lines: []InvoiceLine{{ID: "1", Name: "Hosting"}}}
	r := RecurringInvoice{ID: "rec-1", Name: "Hosting", Interval: "monthly", NextDate: "2026-12-01", PeriodStart: "2026-11-01", PeriodDay: 1, Template: RecurringTemplate(source)}
	days := 7
	d, err := r.Draft("2026-12-03", &Customer{Name: "Neue Anschrift", PaymentTermDays: &days})
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "" || d.Number != "" || d.Status != "draft" || !d.AutomaticNumber || d.PaymentReference != "" || d.AdvancePayment || d.IssuerSnapshot != nil || d.GeneratedXML != "" {
		t.Fatalf("identity left over: %+v", d)
	}
	if d.IssueDate != "2026-12-03" || d.DueDate != "2027-01-02" {
		t.Fatalf("dates: issue %s, due %s", d.IssueDate, d.DueDate)
	}
	if d.PeriodStart != "2026-11-01" || d.PeriodEnd != "2026-11-30" || d.DeliveryDate != "2026-11-30" {
		t.Fatalf("period: %s to %s, supply %s", d.PeriodStart, d.PeriodEnd, d.DeliveryDate)
	}
	if d.Customer.Name != "Neue Anschrift" || d.RecurringID != "rec-1" || d.RecurringName != "Hosting" {
		t.Fatalf("draft: %+v", d)
	}
	d.Lines[0].Name = "Geändert"
	if r.Template.Lines[0].Name != "Hosting" {
		t.Fatal("draft shares its lines with the template")
	}
}

func TestRecurringDraftWithoutDueDateStaysWithout(t *testing.T) {
	r := RecurringInvoice{Interval: "yearly", PeriodStart: "2026-01-01", PeriodDay: 1, Template: InvoiceDraft{IssueDate: "2026-01-01"}}
	d, err := r.Draft("2027-01-01", nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.DueDate != "" {
		t.Fatalf("due date %s", d.DueDate)
	}
}

func TestRecurringWeeklyRhythmsAddDaysAndTwoMonthsKeepTheDay(t *testing.T) {
	for _, tt := range []struct {
		interval, next, period, wantNext, wantPeriod string
		invoiceDay, periodDay                        int
	}{
		{"weekly", "2027-12-27", "2027-12-27", "2028-01-03", "2028-01-03", 27, 27},
		{"every-2-weeks", "2028-02-21", "2028-02-14", "2028-03-06", "2028-02-28", 21, 14},
		{"every-4-weeks", "2027-01-04", "2027-01-04", "2027-02-01", "2027-02-01", 4, 4},
		{"every-2-months", "2027-01-31", "2027-01-31", "2027-03-31", "2027-03-31", 31, 31},
		{"every-2-months", "2027-11-30", "2027-11-30", "2028-01-30", "2028-01-30", 30, 30},
		{"every-2-months", "2027-12-31", "2027-12-31", "2028-02-29", "2028-02-29", 31, 31},
	} {
		r, err := RecurringInvoice{Interval: tt.interval, NextDate: tt.next, PeriodStart: tt.period, InvoiceDay: tt.invoiceDay, PeriodDay: tt.periodDay}.Advance()
		if err != nil || r.NextDate != tt.wantNext || r.PeriodStart != tt.wantPeriod {
			t.Errorf("%s from %s: %s / %s (%v), want %s / %s", tt.interval, tt.next, r.NextDate, r.PeriodStart, err, tt.wantNext, tt.wantPeriod)
		}
	}
	// Weeks never drift with the length of a month: 52 steps are 364 days.
	r := RecurringInvoice{Interval: "weekly", NextDate: "2027-01-01", PeriodStart: "2027-01-01"}
	for i := 0; i < 52; i++ {
		var err error
		if r, err = r.Advance(); err != nil {
			t.Fatal(err)
		}
	}
	if r.NextDate != "2027-12-31" {
		t.Errorf("52 weeks later: %s", r.NextDate)
	}
	for _, id := range []string{"weekly", "every-2-weeks", "every-4-weeks", "monthly", "every-2-months", "quarterly", "half-yearly", "yearly"} {
		if !ValidRecurringInterval(id) {
			t.Errorf("%s must be valid", id)
		}
	}
	if ValidRecurringInterval("daily") || ValidRecurringInterval("") {
		t.Error("unknown rhythm accepted")
	}
	if _, err := (RecurringInvoice{Interval: "daily", NextDate: "2027-01-01", PeriodStart: "2027-01-01"}).Advance(); err == nil {
		t.Error("an unknown rhythm cannot advance")
	}
}
