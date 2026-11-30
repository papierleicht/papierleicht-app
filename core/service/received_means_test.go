package service

import "testing"

// A received invoice keeps the payment means it names, so a payment entered
// by hand can start as cash when the supplier asked for cash.
func TestReceivedInvoiceKeepsItsPaymentMeans(t *testing.T) {
	s := receivedService(t)
	draft := testDraft()
	draft.Profile, draft.Syntax = "facturx-en16931", "cii"
	draft.PaymentMeansCode = "10"
	view, err := s.ValidateInvoice(draft)
	if err != nil {
		t.Fatal(err)
	}
	if got := inspect(t, s, view.XML); got.PaymentMeansCode != "10" {
		t.Fatalf("payment means %q", got.PaymentMeansCode)
	}
}
