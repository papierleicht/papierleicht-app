package service

import (
	"testing"

	"papierleicht.de/core/model"
)

func blockedReceived(id string) model.ReceivedInvoice {
	return receivedFor(id, model.ValidationResult{State: "invalid", Issues: []model.ValidationIssue{{Stage: "rules", RuleID: "BR-CO-15", Severity: "error"}}}, model.Totals{Net: "100.00", Tax: "19.00", Gross: "119.00"})
}

func TestSmallBusinessReviewsNoDocumentForTheVorsteuer(t *testing.T) {
	in := baseInput()
	in.Received = []model.ReceivedInvoice{blockedReceived("plain"), blockedReceived("owed"), blockedReceived("unread")}
	in.ReceivedTax = map[string]receivedTax{
		"plain": {Rates: []taxRate{{Category: "S", Percent: d("19"), Basis: d("100"), Amount: d("19")}}},
		"owed":  {Rates: []taxRate{{Category: "AE", Basis: d("100")}}},
	}
	if got := buildDashboard(in, buildFinanceReport(in)).ReceivedToReview; got != 3 {
		t.Fatalf("regular business: %d", got)
	}
	in.SmallBusiness = true
	// Tax owed as the recipient and unreadable documents still need a look.
	if got := buildDashboard(in, buildFinanceReport(in)).ReceivedToReview; got != 2 {
		t.Fatalf("small business: %d", got)
	}
	undated := blockedReceived("plain")
	undated.Inspection.IssueDate = ""
	in.Received = []model.ReceivedInvoice{undated}
	if got := buildDashboard(in, buildFinanceReport(in)).ReceivedToReview; got != 1 {
		t.Fatal("a document without a date needs one")
	}
}

func TestDashboardSaysWhoFiles(t *testing.T) {
	in := baseInput()
	if got := buildDashboard(in, buildFinanceReport(in)).Filing; got != "self" {
		t.Fatal(got)
	}
	in.Settings.Filing = "advisor"
	if got := buildDashboard(in, buildFinanceReport(in)).Filing; got != "advisor" {
		t.Fatal(got)
	}
}
