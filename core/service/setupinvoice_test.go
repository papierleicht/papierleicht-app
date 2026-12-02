package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/engine"
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
)

func setupDraft(profile, syntax string) (model.InvoiceDraft, model.Company) {
	d := model.NewDraft()
	d.Number, d.IssueDate, d.DeliveryDate, d.DueDate = "RE-2026-007", "2026-12-01", "2026-12-01", "2026-12-22"
	d.Profile, d.Syntax = profile, syntax
	d.Customer = model.Customer{Name: "Beispielkunde GmbH", ContactName: "Erika Beispiel", Email: "rechnung@kunde.example",
		Address: model.Address{Street: "Beispielweg 5", Postcode: "54321", City: "Beispielstadt", Country: "DE"}, Endpoint: "rechnung@kunde.example", EndpointScheme: "EM"}
	d.Lines = []model.InvoiceLine{{ID: "1", Name: "Webdesign Startseite", Quantity: "2", Unit: "HUR", UnitPrice: "95", TaxRate: "19", TaxCategory: "S"}}
	return d, model.Company{Name: "Muster Studio", ContactName: "Max Muster", Email: "info@muster.example", Phone: "0611 12345",
		TaxNumber: "12/345/67890", IBAN: "DE02120300000000202051", PaymentMeansCode: "58", Endpoint: "info@muster.example", EndpointScheme: "EM",
		Address: model.Address{Street: "Musterstraße 1", Additional: "Hinterhaus", Postcode: "12345", City: "Musterstadt", Country: "DE"}}
}

func writeSetupInvoice(t *testing.T, d model.InvoiceDraft, c model.Company, pdf bool) string {
	t.Helper()
	e := engine.New()
	inv, err := e.Build(d, c)
	if err != nil {
		t.Fatal(err)
	}
	data, err := e.XML(inv)
	if err != nil {
		t.Fatal(err)
	}
	name := "rechnung.xml"
	if pdf {
		name = "rechnung.pdf"
		if data, err = pdfinvoice.Render(data); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), name)
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newSetupService(t *testing.T) *MigrationService {
	t.Helper()
	invoices, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { invoices.Close() })
	return NewMigrationService(invoices)
}

func TestSetupInvoiceOffersTheSenderAndSavesNothing(t *testing.T) {
	for _, format := range []struct {
		name, profile, syntax string
		pdf                   bool
	}{{"ZUGFeRD", "facturx-en16931", "cii", true}, {"BASIC", "facturx-basic", "cii", true}, {"XRechnung UBL", "xrechnung-ubl", "ubl", false}, {"XRechnung CII", "xrechnung-cii", "cii", false}} {
		t.Run(format.name, func(t *testing.T) {
			m := newSetupService(t)
			d, c := setupDraft(format.profile, format.syntax)
			d.BuyerReference = "04011000-12345-03"
			got, err := m.PreviewSetupInvoice(writeSetupInvoice(t, d, c, format.pdf))
			if err != nil {
				t.Fatal(err)
			}
			if got.Number != d.Number || got.IssueDate != d.IssueDate || got.Next != "RE-2026-008" || got.TaxStatus != "standard" {
				t.Fatalf("suggestion %+v", got)
			}
			if got.Company.Name != c.Name || got.Company.Address != c.Address || got.Company.TaxNumber != c.TaxNumber || got.Company.VATID != "" ||
				got.Company.IBAN != c.IBAN || got.Company.BankName != "" || got.Company.PaymentMeansCode != "58" || got.Company.SmallBusiness {
				t.Fatalf("company %+v", got.Company)
			}
			// BASIC knows no contacts.
			if format.profile != "facturx-basic" && (got.Company.Email != c.Email || got.Company.Phone != c.Phone || got.Company.ContactName != c.ContactName) {
				t.Fatalf("contact %+v", got.Company)
			}
			if got.Customer.Name != d.Customer.Name || got.Customer.Address != d.Customer.Address || got.Customer.PaymentTermDays == nil ||
				*got.Customer.PaymentTermDays != 21 || got.Customer.BuyerReference != d.BuyerReference {
				t.Fatalf("customer %+v", got.Customer)
			}
			lists, err := m.invoices.ApplicationLists()
			if err != nil || len(lists.Customers) != 0 {
				t.Fatalf("saved customers %v err=%v", lists.Customers, err)
			}
			if overview, err := m.Overview(); err != nil || overview.Total != 0 {
				t.Fatalf("archived %+v err=%v", overview, err)
			}
		})
	}
}

func TestSetupInvoiceRecognizesSmallBusinessOnlyFromTheInvoice(t *testing.T) {
	m := newSetupService(t)
	d, c := setupDraft("facturx-en16931", "cii")
	c.SmallBusiness = true
	d.TaxTreatment, d.DeliveryDate = "small-business", ""
	d.Lines[0].TaxRate, d.Lines[0].TaxCategory = "0", "E"
	got, err := m.PreviewSetupInvoice(writeSetupInvoice(t, d, c, true))
	if err != nil || got.TaxStatus != "small-business" || !got.Company.SmallBusiness {
		t.Fatalf("small business %+v err=%v", got, err)
	}
	d.TaxTreatment, d.TaxExemptionReason = "exempt", "Steuerfrei nach § 4 Nr. 21 UStG"
	c.SmallBusiness = false
	got, err = m.PreviewSetupInvoice(writeSetupInvoice(t, d, c, true))
	if err != nil || got.TaxStatus != "" || got.Company.SmallBusiness {
		t.Fatalf("exempt %+v err=%v", got, err)
	}
}

func TestSetupInvoiceIsTakenOverOnce(t *testing.T) {
	m := newSetupService(t)
	d, c := setupDraft("facturx-en16931", "cii")
	path := writeSetupInvoice(t, d, c, true)
	if _, err := m.invoices.CompleteSetup(c); err != nil {
		t.Fatal(err)
	}
	taken, err := m.TakeSetupInvoice(path, SetupInvoiceChoice{Customer: true, Number: true})
	if err != nil || taken.Next != "RE-2026-008" || taken.Customer.ID == "" {
		t.Fatalf("taken %+v err=%v", taken, err)
	}
	draft := model.NewDraft()
	draft.IssueDate, draft.AutomaticNumber = "2026-12-05", true
	if draft, err = m.invoices.store.RefreshDraftNumber(draft); err != nil || draft.Number != "RE-2026-008" {
		t.Fatalf("next number %q err=%v", draft.Number, err)
	}
	overview, err := m.Overview()
	if err != nil || overview.Total != 1 {
		t.Fatalf("archive %+v err=%v", overview, err)
	}
	// A second run adds neither the file nor the customer again.
	again, err := m.TakeSetupInvoice(path, SetupInvoiceChoice{Customer: true})
	if err != nil || again.Customer.ID != taken.Customer.ID || again.Next != "" {
		t.Fatalf("again %+v err=%v", again, err)
	}
	if overview, _ = m.Overview(); overview.Total != 1 {
		t.Fatalf("archived twice: %+v", overview)
	}
}

func TestSetupInvoiceTakesOnlyWhatWasChosen(t *testing.T) {
	m := newSetupService(t)
	d, c := setupDraft("facturx-en16931", "cii")
	if _, err := m.invoices.CompleteSetup(c); err != nil {
		t.Fatal(err)
	}
	if _, err := m.TakeSetupInvoice(writeSetupInvoice(t, d, c, true), SetupInvoiceChoice{}); err != nil {
		t.Fatal(err)
	}
	lists, err := m.invoices.ApplicationLists()
	if err != nil || len(lists.Customers) != 0 {
		t.Fatalf("customers %v err=%v", lists.Customers, err)
	}
	series, err := m.invoices.store.StandardSeries()
	if err != nil || series == "RE-{JJJJ}-{NNN}" {
		t.Fatalf("series %q err=%v", series, err)
	}
}

func TestSetupInvoiceRefusesOtherFiles(t *testing.T) {
	m := newSetupService(t)
	dir := t.TempDir()
	write := func(name, data string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, path := range []string{"", "relativ.pdf", dir, filepath.Join(dir, "fehlt.pdf"), write("scan.pdf", "%PDF-1.4"), write("notiz.xml", "<a/>"), write("bild.png", "x")} {
		if _, err := m.PreviewSetupInvoice(path); err == nil {
			t.Fatalf("%q accepted", path)
		}
	}
	d, c := setupDraft("facturx-en16931", "cii")
	d.Kind, d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "credit-note", "RE-2026-006", "2026-11-01"
	if _, err := m.PreviewSetupInvoice(writeSetupInvoice(t, d, c, false)); err == nil || !strings.Contains(err.Error(), "Gutschrift") {
		t.Fatalf("credit note: %v", err)
	}
}
