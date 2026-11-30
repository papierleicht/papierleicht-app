package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

func incomeRecord(id, kind, date, gross, rate string) store.Income {
	x := store.Income{ID: id, Number: "E-" + id, Kind: kind, Date: date, TaxDate: date, Partner: "Musterkunde", Gross: gross, TaxRate: rate, BookingID: "b-" + id, BookingAmount: gross}
	if x.FromSupplier() {
		x.Category = "edv"
	}
	parts := x.Parts()
	net, tax := d("0"), d("0")
	for _, p := range parts {
		net, tax = net.Add(p.Net), tax.Add(p.Tax)
	}
	x.Net, x.Tax = money(net), money(tax)
	return x
}

func octoberPeriod(t *testing.T) taxforms.Period {
	t.Helper()
	p, ok := taxforms.PeriodByID("2026-10", "monthly", false)
	if !ok {
		t.Fatal("period")
	}
	return p
}

func kzAmount(r taxforms.VATReturn, kz string) string {
	for _, f := range r.Fields {
		if f.Kz == kz {
			return f.Amount
		}
	}
	return ""
}

func eurAmount(fields []taxforms.Field, kz string) string {
	for _, f := range fields {
		if f.Kz == kz {
			return f.Amount
		}
	}
	return ""
}

// With Soll-Versteuerung an invoice from another program was declared there:
// its payment is income, but no new tax.
func TestDeclaredLegacyPaymentIsIncomeWithoutNewTax(t *testing.T) {
	in := baseInput()
	x := incomeRecord("1", store.IncomeLegacy, "2026-10-05", "1190.00", "19")
	x.Declared = true
	in.Incomes = []store.Income{x}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if r.Income.Amount != "1190.00" || r.OutputTax.Amount != "0.00" {
		t.Fatalf("income %s tax %s", r.Income.Amount, r.OutputTax.Amount)
	}
	if got := buildVATReturn(in, octoberPeriod(t), TaxSetup{}).Payable; got != "0.00" {
		t.Fatalf("payable %s", got)
	}
}

// With Ist-Versteuerung the tax arises with the payment, whatever supply date.
func TestLegacyPaymentIsTaxedWithThePaymentUnderIst(t *testing.T) {
	in := baseInput()
	in.Settings.TaxBasis = "ist"
	x := incomeRecord("1", store.IncomeLegacy, "2026-10-05", "1190.00", "19")
	x.TaxDate = "2025-11-30"
	in.Incomes = []store.Income{x}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	v := buildVATReturn(in, octoberPeriod(t), TaxSetup{})
	if r.OutputTax.Amount != "190.00" || kzAmount(v, "81") != "1000" || v.Payable != "190.00" {
		t.Fatalf("report %s return %+v", r.OutputTax.Amount, v)
	}
}

func TestOtherIncomeFollowsItsRate(t *testing.T) {
	in := baseInput()
	mixed := incomeRecord("m", store.IncomeOther, "2026-10-07", "226.00", store.RateMixed)
	mixed.ReducedGross = "107.00"
	later := incomeRecord("l", store.IncomeOther, "2026-10-30", "119.00", "19")
	later.TaxDate = "2026-11-02" // supplied in the next month
	in.Incomes = []store.Income{
		incomeRecord("a", store.IncomeOther, "2026-10-05", "107.00", "7"),
		incomeRecord("e", store.IncomeOther, "2026-10-06", "50.00", store.RateExempt),
		incomeRecord("n", store.IncomeOther, "2026-10-06", "300.00", "none"),
		mixed, later,
	}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	v := buildVATReturn(in, octoberPeriod(t), TaxSetup{})
	if r.Income.Amount != "802.00" || r.OutputTax.Amount != "33.00" {
		t.Fatalf("income %s tax %s", r.Income.Amount, r.OutputTax.Amount)
	}
	if kzAmount(v, "81") != "100" || kzAmount(v, "86") != "200" || kzAmount(v, "48") != "50" || v.Payable != "33.00" || len(v.Issues) != 0 {
		t.Fatalf("return %+v", v)
	}
}

// A supplier's credit reduces expense and input tax; a payment that came back
// reduces the expense only, because the invoice and its tax remain.
func TestMoneyBackFromSuppliers(t *testing.T) {
	in := baseInput()
	in.Incomes = []store.Income{
		incomeRecord("r", store.IncomeRefund, "2026-10-08", "119.00", "19"),
		incomeRecord("z", store.IncomeReturn, "2026-10-09", "59.50", "19"),
	}
	r := buildFinanceReport(in)
	assertTraceable(t, r)
	if r.Income.Amount != "0.00" || r.Expenses.Amount != "-178.50" || r.InputTax.Amount != "-19.00" {
		t.Fatalf("income %s expenses %s input tax %s", r.Income.Amount, r.Expenses.Amount, r.InputTax.Amount)
	}
	if v := buildVATReturn(in, octoberPeriod(t), TaxSetup{}); kzAmount(v, "66") != "-19.00" || v.Payable != "19.00" {
		t.Fatalf("return %+v", v)
	}
}

func TestSmallBusinessCountsIncomeGrossAndTowardsTheLimit(t *testing.T) {
	in := baseInput()
	in.SmallBusiness = true
	in.Incomes = []store.Income{
		incomeRecord("a", store.IncomeOther, "2026-10-05", "24000.00", store.RateExempt),
		incomeRecord("n", store.IncomeOther, "2026-10-06", "5000.00", "none"),
	}
	if st := smallBusinessStatus(in, 2026); st.Turnover != "24000.00" || st.State != "near" {
		t.Fatalf("limit %+v", st)
	}
	if v := buildVATReturn(in, octoberPeriod(t), TaxSetup{SmallBusiness: true}); v.Payable != "0.00" {
		t.Fatalf("return %+v", v)
	}
}

// The whole way: CSV booking, legacy invoice, income with a file, EÜR, export.
func TestLegacyInvoiceIsPaidByABooking(t *testing.T) {
	s, _ := reconciliationService(t)
	doc, added, err := s.store.AddLegacyDocument(model.LegacyDocument{Source: "wiso", SourceID: "x1", Direction: "outgoing", Kind: "invoice", Number: "ALT-77", Date: "2025-12-01",
		Partner: "Altkunde GmbH", Currency: "EUR", Net: "1000.00", Tax: "190.00", Gross: "1190.00", EInvoice: true, Files: []model.LegacyFile{{Name: "ALT-77.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.7 alt")}}})
	if err != nil || !added {
		t.Fatal(added, err)
	}
	if _, err = s.ImportPaymentCSV("DE1", csvHead+"2026-01-15;1250;EUR;Altkunde GmbH;;Rechnung ALT-77 und Zuschuss;\n"); err != nil {
		t.Fatal(err)
	}
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 1 {
		t.Fatalf("pending %+v %v", r.Pending, err)
	}
	booking := r.Pending[0].Booking.ID
	matches, err := s.LegacyMatches("outgoing", booking, "")
	if err != nil || len(matches) != 1 || matches[0].TaxRate != "19" || len(matches[0].Reasons) != 2 {
		t.Fatalf("matches %+v %v", matches, err)
	}

	income := store.Income{Kind: store.IncomeLegacy, Partner: "Altkunde GmbH", DocumentNumber: "ALT-77", Gross: "1190,00", TaxRate: "19", Declared: true, BookingID: booking, LegacyID: doc.ID,
		Date: "1999-01-01", BookingAmount: "9999999"}
	saved, err := s.SaveIncome(IncomeUpload{Income: income})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Date != "2026-01-15" || saved.BookingAmount != "1250.00" || saved.Net != "1000.00" || saved.Tax != "190.00" || saved.Number == "" {
		t.Fatalf("saved %+v", saved)
	}
	// The rest of the booking stays open and takes another income, never more.
	r, _ = s.ReconcilePayments()
	if len(r.Pending) != 1 || r.Pending[0].Remaining != "60.00" || len(r.Incomes) != 1 {
		t.Fatalf("after income %+v", r)
	}
	more := store.Income{Kind: store.IncomeOther, Partner: "Stadt", Gross: "60.01", TaxRate: "none", BookingID: booking}
	if _, err = s.SaveIncome(IncomeUpload{Income: more}); err == nil {
		t.Fatal("booking overspent")
	}
	more.Gross, more.AttachmentName, more.AttachmentType = "60.00", "bescheid.pdf", "application/pdf"
	grant, err := s.SaveIncome(IncomeUpload{Income: more, File: base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 neu"))})
	if err != nil || grant.FileSum == "" || len(grant.Attachment) != 0 {
		t.Fatalf("grant %+v %v", grant, err)
	}
	if r, _ = s.ReconcilePayments(); len(r.Pending) != 0 {
		t.Fatalf("still pending %+v", r.Pending)
	}
	// Nothing else may use the booking, and it cannot disappear.
	if err = s.SetBookingTreatment(booking, "private", ""); err == nil {
		t.Fatal("treated although recorded")
	}
	if err = s.RemovePaymentBooking(booking, "doppelt"); err == nil || !strings.Contains(err.Error(), "Einnahme") {
		t.Fatalf("removed: %v", err)
	}
	if matches, _ = s.LegacyMatches("outgoing", booking, ""); matches[0].Paid != "1190.00" || len(matches[0].Reasons) != 0 {
		t.Fatalf("paid invoice suggested again: %+v", matches)
	}

	view, err := s.EUR(2026)
	if err != nil || eurAmount(view.EUR.Income, "112") != "1000.00" || eurAmount(view.EUR.Income, "140") != "190.00" || eurAmount(view.EUR.Income, "103") != "60.00" {
		t.Fatalf("EÜR %+v %v", view.EUR.Income, err)
	}

	// A later file closes the gap; a second one does not replace it.
	if _, err = s.AttachIncomeFile(saved.ID, "alt.xml", "application/xml", base64.StdEncoding.EncodeToString([]byte("<?xml version=\"1.0\"?><a/>"))); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AttachIncomeFile(saved.ID, "alt.pdf", "application/pdf", base64.StdEncoding.EncodeToString([]byte("%PDF"))); err == nil {
		t.Fatal("file replaced")
	}
	report, err := s.store.VerifyAudit(nil)
	if err != nil || !report.OK {
		t.Fatalf("change log %+v %v", report.Problems, err)
	}
	records, err := s.auditRecords("2026-01-01", "2026-12-31")
	if err != nil || len(records.Incomes) != 2 {
		t.Fatalf("records %+v %v", records.Incomes, err)
	}
	files, err := s.auditDocuments(records)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, f := range files {
		if strings.HasPrefix(f.Key, "income:") {
			if data, err := f.Read(); err != nil || len(data) == 0 {
				t.Fatal(f.Key, err)
			}
			found++
		}
	}
	if found != 2 {
		t.Fatalf("files %d", found)
	}

	// A cancelled income opens the booking again and is not assigned by itself.
	if _, err = s.CancelIncome(saved.ID, "falsche Rechnung"); err != nil {
		t.Fatal(err)
	}
	if r, _ = s.ReconcilePayments(); len(r.Pending) != 1 || r.Pending[0].Remaining != "1190.00" || len(r.Incomes) != 2 {
		t.Fatalf("after cancel %+v", r.Pending)
	}
}

func TestOutgoingBookingIsNoIncome(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-01-15;-20;EUR;Bank;;Gebühr;\n"); err != nil {
		t.Fatal(err)
	}
	r, _ := s.ReconcilePayments()
	if _, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Partner: "Bank", Gross: "20", TaxRate: "none", BookingID: r.Pending[0].Booking.ID}}); err == nil {
		t.Fatal("outgoing booking recorded as income")
	}
}

func TestIncomesInDatev(t *testing.T) {
	in := datevInput{From: "2026-01-01", To: "2026-03-31", Created: datevCases("SKR03").Created, Settings: datevSettings("SKR03"), TaxBasis: "soll"}
	legacy := incomeRecord("l", store.IncomeLegacy, "2026-01-10", "1190.00", "19")
	legacy.Declared, legacy.LegacyID = true, "leg-1"
	in.Incomes = []store.Income{
		legacy,
		incomeRecord("o", store.IncomeOther, "2026-01-11", "119.00", "19"),
		incomeRecord("n", store.IncomeOther, "2026-01-12", "500.00", "none"),
		incomeRecord("r", store.IncomeRefund, "2026-01-13", "59.50", "19"),
		incomeRecord("z", store.IncomeReturn, "2026-01-14", "11.90", "19"),
	}
	b := buildDatevExport(in)
	got := map[string]int{}
	for _, x := range b.Bookings {
		got[x.DocKind+"|"+x.DocID+"|"+x.Amount.StringFixed(2)+"|"+x.Side+"|"+x.CounterAccount+"|"+x.TaxKey]++
	}
	for _, want := range []string{
		"income|o|119.00|S|8400|", "income|r|59.50|S|4806|9",
		"payment|l|1190.00|S|10000|", "payment|o|119.00|S|10000|", "payment|r|59.50|S|70000|", "payment|z|11.90|S|70000|",
	} {
		if got[want] != 1 {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if len(b.Bookings) != 6 || b.Preview.Incomes != 2 {
		t.Fatalf("bookings %d incomes %d: %v", len(b.Bookings), b.Preview.Incomes, got)
	}
	codes := map[string]int{}
	for _, i := range b.Preview.Issues {
		codes[i.Code] = len(i.Entries)
	}
	if codes["income_payment_only"] != 2 || codes["income_without_account"] != 1 || codes["income_without_file"] != 2 {
		t.Fatalf("issues %v", codes)
	}
}

func TestDatevZipHoldsTheFileOfAnIncome(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-01-15;119;EUR;Agentur;;Provision;\n"); err != nil {
		t.Fatal(err)
	}
	r, _ := s.ReconcilePayments()
	x := store.Income{Kind: store.IncomeOther, Partner: "Agentur", Gross: "119", TaxRate: "19", BookingID: r.Pending[0].Booking.ID, AttachmentName: "gutschrift.pdf", AttachmentType: "application/pdf"}
	saved, err := s.SaveIncome(IncomeUpload{Income: x, File: base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 beleg"))})
	if err != nil {
		t.Fatal(err)
	}
	in := datevInput{From: "2026-01-01", To: "2026-03-31", Created: datevCases("SKR03").Created, Settings: datevSettings("SKR03"), TaxBasis: "soll", Incomes: []store.Income{saved}}
	data, missing, err := s.datevDocuments(in, buildDatevExport(in))
	if err != nil || len(missing) != 0 {
		t.Fatal(missing, err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 1 || !strings.HasPrefix(z.File[0].Name, "Ausgang/") || !strings.HasSuffix(z.File[0].Name, "gutschrift.pdf") {
		t.Fatalf("zip %+v %v", z, err)
	}
}

// Documents from other programs prove either incomes or expenses, never both.
func TestLegacyDocumentsBelongToIncomesOrExpenses(t *testing.T) {
	s, _ := reconciliationService(t)
	add := func(id, direction string) string {
		t.Helper()
		d, added, err := s.store.AddLegacyDocument(model.LegacyDocument{Source: "wiso", SourceID: id, Direction: direction, Kind: "document", Partner: id, Files: []model.LegacyFile{{Name: id + ".pdf", MIME: "application/pdf", Data: []byte("%PDF " + id)}}})
		if err != nil || !added {
			t.Fatal(id, added, err)
		}
		return d.ID
	}
	own, bill, open, other := add("eigene", "outgoing"), add("lieferant", "incoming"), add("offen", ""), add("offen2", "")
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-01-15;100;EUR;Kunde;;Zahlung;\n2026-01-16;-50;EUR;Laden;;Kauf;\n"); err != nil {
		t.Fatal(err)
	}
	r, _ := s.ReconcilePayments()
	booking, paidOut := "", ""
	for _, p := range r.Pending {
		if strings.HasPrefix(p.Remaining, "-") {
			paidOut = p.Booking.ID
		} else {
			booking = p.Booking.ID
		}
	}
	ids := func(side string) string {
		t.Helper()
		list, err := s.LegacyMatches(side, booking, "")
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, m := range list {
			names = append(names, m.Document.Partner)
		}
		return strings.Join(names, ",")
	}
	if got := ids("outgoing"); !strings.HasPrefix(got, "eigene,") || strings.Contains(got, "lieferant") {
		t.Fatalf("incomes: %s", got)
	}
	if got := ids("incoming"); !strings.HasPrefix(got, "lieferant,") || strings.Contains(got, "eigene") {
		t.Fatalf("expenses: %s", got)
	}
	income := func(kind, legacy string) error {
		_, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: kind, Partner: "X", Gross: "10", TaxRate: "none", Category: "edv", BookingID: booking, LegacyID: legacy}})
		return err
	}
	expense := func(legacy, bookingID string) (store.Expense, error) {
		return s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-01-16", PaidDate: "2026-01-16", Supplier: "Laden", Category: "edv", Gross: "50", TaxRate: "19", PaidWith: "bank", BookingID: bookingID, LegacyID: legacy}})
	}
	if err := income(store.IncomeLegacy, bill); err == nil || !strings.Contains(err.Error(), "Ausgaben") {
		t.Fatalf("supplier's bill proves an income: %v", err)
	}
	if err := income(store.IncomeRefund, own); err == nil || !strings.Contains(err.Error(), "Einnahmen") {
		t.Fatalf("own invoice proves a refund: %v", err)
	}
	if _, err := expense(own, paidOut); err == nil {
		t.Fatal("own invoice proves an expense")
	}
	// A refused record leaves the document unsorted; using it sorts it.
	if err := income(store.IncomeLegacy, open); err != nil {
		t.Fatal(err)
	}
	docs, _ := s.store.LegacyDocuments(store.LegacyFilter{Direction: "outgoing"})
	if len(docs) != 2 {
		t.Fatalf("sorted by use: %+v", docs)
	}
	if err := s.store.SetLegacySide([]string{open}, "incoming"); err == nil {
		t.Fatal("a document in use changed sides")
	}
	if err := s.store.SetLegacySide([]string{own}, "incoming"); err == nil {
		t.Fatal("invoice data overruled")
	}
	if err := s.store.SetLegacySide([]string{other}, "incoming"); err != nil {
		t.Fatal(err)
	}
	saved, err := expense(other, paidOut)
	if err != nil {
		t.Fatal(err)
	}
	if name, data, err := s.expenseFile(expenseDatevDoc(saved)); err != nil || name != "offen2.pdf" || len(data) == 0 {
		t.Fatalf("evidence %s %v", name, err)
	}
	if left, _ := s.store.LegacyDocuments(store.LegacyFilter{Direction: "unsorted"}); len(left) != 0 {
		t.Fatalf("unsorted %+v", left)
	}
	records, _ := s.auditRecords("2026-01-01", "2026-12-31")
	files, err := s.auditDocuments(records)
	if err != nil {
		t.Fatal(err)
	}
	paths := ""
	for _, f := range files {
		paths += f.Path + " "
	}
	if !strings.Contains(paths, "belege/einnahmen/E-") || !strings.Contains(paths, "belege/ausgaben/B-") {
		t.Fatalf("paths %s", paths)
	}
	if report, err := s.store.VerifyAudit(nil); err != nil || !report.OK {
		t.Fatalf("change log %+v %v", report.Problems, err)
	}
}

func TestImportSortsFilesWithoutInvoiceData(t *testing.T) {
	s, _ := reconciliationService(t)
	m := NewMigrationService(s)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rechnung.pdf"), []byte("%PDF-1.4 leer"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := m.PreviewFiles([]string{dir})
	if err != nil || preview.Unsorted != 1 {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if _, err = m.ImportFiles("andere", []string{dir}, "beides"); err == nil {
		t.Fatal("unknown side accepted")
	}
	if r, err := m.ImportFiles("andere", []string{dir}, "outgoing"); err != nil || r.Imported != 1 {
		t.Fatalf("import %+v %v", r, err)
	}
	docs, _ := m.Archive(store.LegacyFilter{Direction: "outgoing"})
	if len(docs) != 1 || docs[0].DirectionBy != "user" {
		t.Fatalf("archive %+v", docs)
	}
	// The user's decision can change, unlike what invoice data say.
	if err = m.SetArchiveSide([]string{docs[0].ID}, "incoming"); err != nil {
		t.Fatal(err)
	}
	if docs, _ = m.Archive(store.LegacyFilter{Direction: "incoming"}); len(docs) != 1 {
		t.Fatalf("archive %+v", docs)
	}
}

// Without another document the entry itself is the proof: it says what it was
// for, is written out as a PDF and can be confirmed later.
func TestEntriesCanBeTheirOwnProof(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-01-15;300;EUR;Agentur;;Provision;\n2026-01-16;-24;EUR;Parkhaus;;Parken;\n2026-01-17;-9,90;EUR;Bank;;Kontoführung;\n2026-01-18;50;EUR;Amt;;Zuschuss;\n"); err != nil {
		t.Fatal(err)
	}
	r, _ := s.ReconcilePayments()
	by := map[string]string{}
	for _, p := range r.Pending {
		by[p.Booking.Data.CounterpartyName] = p.Booking.ID
	}
	if _, err := s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	x := store.Income{Kind: store.IncomeOther, Partner: "Agentur", Gross: "300", TaxRate: "19", BookingID: by["Agentur"], SelfProof: true}
	if _, err := s.SaveIncome(IncomeUpload{Income: x}); err == nil || !strings.Contains(err.Error(), "wofür") {
		t.Fatalf("own proof without purpose: %v", err)
	}
	x.Note, x.ProofReason = "Provision Oktober", "Nicht bekommen"
	saved, err := s.SaveIncome(IncomeUpload{Income: x})
	if err != nil || saved.ProofAt == "" {
		t.Fatalf("%+v %v", saved, err)
	}
	if name, data, err := s.incomeEvidence(saved.ID); err != nil || !strings.HasPrefix(name, "Eigenbeleg E-") || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("%s %d %v", name, len(data), err)
	}
	later, err := s.SaveIncome(IncomeUpload{Income: store.Income{Kind: store.IncomeOther, Partner: "Amt", Gross: "50", TaxRate: "none", BookingID: by["Amt"]}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmIncomeProof(later.ID, "", ""); err == nil {
		t.Fatal("confirmed without purpose")
	}
	if later, err = s.ConfirmIncomeProof(later.ID, "Zuschuss Messe", ""); err != nil || !later.SelfProof || later.Note == "" {
		t.Fatalf("%+v %v", later, err)
	}
	expense := func(id, supplier, category, gross, note string, self bool) store.Expense {
		t.Helper()
		e, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Date: "2026-01-16", PaidDate: "2026-01-16", Supplier: supplier, Category: category, Gross: gross, TaxRate: "none", PaidWith: "bank", BookingID: id, Note: note, SelfProof: self}})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	parking := expense(by["Parkhaus"], "Parkhaus", "fahrtkosten", "24", "Kundentermin", true)
	fees := expense(by["Bank"], "Bank", "bank", "9.90", "", false)
	missing := expense("", "Laden", "edv", "5", "", false)
	if name, data, err := s.expenseFile(expenseDatevDoc(parking)); err != nil || !strings.HasPrefix(name, "Eigenbeleg") || len(data) == 0 {
		t.Fatalf("%s %v", name, err)
	}
	if expenseProof(parking) != "self" || expenseProof(fees) != "statement" || expenseProof(missing) != "" {
		t.Fatal("proofs", expenseProof(parking), expenseProof(fees), expenseProof(missing))
	}
	// In a closed period the proof can still be confirmed, amounts cannot change.
	if _, err = s.store.LockPeriod("", "2026-06-30"); err != nil {
		t.Fatal(err)
	}
	missing.SelfProof, missing.Note = true, "Kabel"
	if missing, err = s.SaveExpense(ExpenseUpload{Expense: missing}); err != nil || missing.ProofAt == "" {
		t.Fatalf("%+v %v", missing, err)
	}
	missing.Gross = "6"
	if _, err = s.SaveExpense(ExpenseUpload{Expense: missing}); err == nil {
		t.Fatal("closed amount changed")
	}
	records, _ := s.auditRecords("2026-01-01", "2026-12-31")
	files, err := s.auditDocuments(records)
	if err != nil {
		t.Fatal(err)
	}
	own := 0
	for _, f := range files {
		if strings.Contains(f.Path, "eigenbeleg") || strings.HasPrefix(f.Key, "income:") {
			if data, err := f.Read(); err != nil || !bytes.HasPrefix(data, []byte("%PDF")) {
				t.Fatal(f.Key, err)
			}
			own++
		}
	}
	if own != 4 {
		t.Fatalf("proofs in the export: %d", own)
	}
	if report, err := s.store.VerifyAudit(nil); err != nil || !report.OK {
		t.Fatalf("change log %+v %v", report.Problems, err)
	}
}

// A service for a business abroad is taxed there: Kz 21 and the
// Zusammenfassende Meldung, or Kz 45 outside the EU.
func TestIncomeFromBusinessesAbroad(t *testing.T) {
	in := baseInput()
	in.Settings.TaxBasis = "ist"
	eu := incomeRecord("eu", store.IncomeOther, "2026-11-03", "500.00", store.RateEU)
	eu.TaxDate, eu.Country, eu.VATID = "2026-10-31", "IE", "IE1234567X"
	us := incomeRecord("us", store.IncomeOther, "2026-10-20", "200.00", store.RateAbroad)
	us.Country = "US"
	in.Incomes = []store.Income{eu, us}
	v := buildVATReturn(in, octoberPeriod(t), TaxSetup{})
	if kzAmount(v, "21") != "500" || kzAmount(v, "45") != "200" || v.Payable != "0.00" || len(v.Issues) != 0 {
		t.Fatalf("return %+v", v)
	}
	zm := zmSales(in)
	if len(zm) != 1 || zm[0].VATID != "IE1234567X" || !zm[0].Services || zm[0].Entry.Date != "2026-10-31" {
		t.Fatalf("ZM %+v", zm)
	}
	in.SmallBusiness = true
	if len(zmSales(in)) != 0 {
		t.Fatal("small businesses file no ZM")
	}
	for _, bad := range []store.Income{
		{TaxRate: store.RateEU, Country: "IE"}, {TaxRate: store.RateEU, Country: "US", VATID: "US123"}, {TaxRate: store.RateEU, Country: "DE", VATID: "DE123456789"},
		{TaxRate: store.RateAbroad, Country: "IE"}, {TaxRate: store.RateAbroad},
	} {
		bad.Kind, bad.Date, bad.Partner, bad.Gross, bad.BookingID, bad.BookingAmount = store.IncomeOther, "2026-01-01", "X", "1", "b", "1.00"
		s, _ := reconciliationService(t)
		if _, err := s.store.AddIncome(bad, validIncomeCategory); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestSoldAssetHasItsOwnLine(t *testing.T) {
	x := taxforms.Income{Category: "S", Net: d("1000"), Tax: d("190"), Asset: true, Entry: taxforms.Entry{ID: "a"}}
	e := taxforms.BuildEUR(2026, false, []taxforms.Income{x}, nil, nil, nil, nil)
	if eurAmount(e.Income, "102") != "1000.00" || eurAmount(e.Income, "140") != "190.00" || eurAmount(e.Income, "112") != "" || len(e.Issues) != 1 {
		t.Fatalf("%+v", e)
	}
	if small := taxforms.BuildEUR(2026, true, []taxforms.Income{{Category: "E", Net: d("1000"), Asset: true}}, nil, nil, nil, nil); eurAmount(small.Income, "102") != "1000.00" || eurAmount(small.Income, "111") != "" {
		t.Fatalf("%+v", small)
	}
}
