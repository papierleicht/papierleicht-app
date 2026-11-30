package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

// A credit note or corrected invoice keeps the links and the item attributes
// of the invoice it corrects; the links never reach its XML.
func TestCorrectionKeepsLinksAndAttributes(t *testing.T) {
	s := newTestService(t)
	project := model.Link{Kind: "ext:projects:project", ID: "p1", Label: "Projekt"}
	d := testDraft()
	d.Number = "LINK-2026-001"
	d.Links = []model.Link{project}
	d.Lines[0].Links = []model.Link{{Kind: "ext:projects:item", ID: "i1"}}
	d.Lines[0].Attributes = []model.LineAttribute{{Name: "Seriennummer", Value: "SN-1"}}
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(issued.XML, "p1") || strings.Contains(issued.XML, "ext:") || !strings.Contains(issued.XML, "SN-1") {
		t.Fatal("links reached the XML or attributes did not")
	}
	correction, err := s.CreateCorrectionDraft(issued.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := correction.Draft
	if len(c.Links) != 1 || c.Links[0] != project || len(c.Lines[0].Links) != 1 || c.Lines[0].Links[0].ID != "i1" || len(c.Lines[0].Attributes) != 1 {
		t.Fatalf("correction %+v", c)
	}
	linking, err := s.InvoicesLinkingTo(project.Kind, project.ID)
	if err != nil || len(linking) != 2 || linking[0].ID != c.ID || linking[0].Kind != "credit-note" || linking[0].Status != "draft" || linking[1].Status != "issued" {
		t.Fatalf("linking %+v %v", linking, err)
	}
	stored, err := s.OpenInvoice(issued.Draft.ID)
	if err != nil || len(stored.Draft.Links) != 1 {
		t.Fatalf("issued invoice lost its links: %v", err)
	}

	// A recurring invoice made from it is a copy: the module's links stay
	// behind, its own purchase sources and the attributes come along.
	plan, err := s.RecurringFromInvoice(issued.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Template.Links) != 0 || len(plan.Template.Lines[0].Links) != 0 || len(plan.Template.Lines[0].Attributes) != 1 {
		t.Fatalf("template %+v", plan.Template)
	}
}

func TestPurchaseSourceOfAModule(t *testing.T) {
	s := newTestService(t)
	d := testDraft()
	d.Number = "LINK-2026-002"
	d.TaxTreatment = "margin-goods"
	d.Lines = []model.InvoiceLine{{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", Unit: "C62", UnitPrice: "5000", TaxCategory: "E"}}
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	source := model.Link{Kind: "ext:projects:item", ID: "i9", Label: "Ankauf aus dem Projekt"}
	if err = s.SetPurchasePrices(issued.Draft.ID, map[string]model.PurchaseAssignment{"car": {Price: "4000", Source: &source}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.OpenInvoice(issued.Draft.ID)
	if err != nil || got.Draft.Lines[0].PurchaseSource == nil || *got.Draft.Lines[0].PurchaseSource != source || got.Draft.Lines[0].PurchasePrice != "4000.00" {
		t.Fatalf("line %+v %v", got.Draft.Lines[0], err)
	}
	for _, bad := range []model.Link{{Kind: "ext:Projects:item", ID: "1"}, {Kind: "ext:projects", ID: "1"}, {Kind: "invoice", ID: "1"}, {Kind: model.LinkExpense}} {
		if err = s.SetPurchasePrices(issued.Draft.ID, map[string]model.PurchaseAssignment{"car": {Price: "4000", Source: &bad}}); err == nil {
			t.Fatalf("source %+v accepted", bad)
		}
	}
	// An empty source removes it.
	if err = s.SetPurchasePrices(issued.Draft.ID, map[string]model.PurchaseAssignment{"car": {Price: "4000", Source: &model.Link{}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.OpenInvoice(issued.Draft.ID); got.Draft.Lines[0].PurchaseSource != nil {
		t.Fatalf("source kept %+v", got.Draft.Lines[0].PurchaseSource)
	}
}
