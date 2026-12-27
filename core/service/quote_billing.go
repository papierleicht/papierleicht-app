package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/einvoice"
	"papierleicht.de/core/model"
)

// An accepted quote carries its whole billing: advance invoices over a share of
// it, then one invoice over what is left (a Restrechnung) or over all of it.

// QuoteAdvanceRequest is the advance the user asks for: Mode "percent" takes
// Value percent of the quote, "amount" a gross amount of Value. Value is a
// plain decimal ("30", "487.31").
type QuoteAdvanceRequest struct {
	Mode  string `json:"mode"`
	Value string `json:"value"`
}

// QuoteAdvancePlan is what the advance invoice will state, per tax group of the
// quote and in total, as the invoice engine computes it.
type QuoteAdvancePlan struct {
	// Description names each position, e.g. "Anzahlung 30 % gemäß Angebot
	// AN-2026-0002 vom 10.12.2026".
	Description string `json:"description"`
	QuoteNet    string `json:"quoteNet"`
	QuoteGross  string `json:"quoteGross"`
	// Earlier is the gross of the advance invoices the quote has already.
	Earlier string              `json:"earlier"`
	Net     string              `json:"net"`
	Tax     string              `json:"tax"`
	Gross   string              `json:"gross"`
	Groups  []QuoteAdvanceGroup `json:"groups"`
}

// QuoteAdvanceGroup is one tax group of the advance: its share of the quote's
// net amount in that group and the Umsatzsteuer on it.
type QuoteAdvanceGroup struct {
	Category string `json:"category"`
	Rate     string `json:"rate"`
	QuoteNet string `json:"quoteNet"`
	Net      string `json:"net"`
	Tax      string `json:"tax"`
	Gross    string `json:"gross"`
}

// QuoteRemainder is what the invoice over the rest of a quote starts from: the
// advance invoices it deducts and the whole supply per tax group as the quote
// states it. The user may change the supply where the work differed.
type QuoteRemainder struct {
	Advances []RemainderAdvance `json:"advances"`
	Totals   []RemainderTotal   `json:"totals"`
}

// quoteGroup is one tax group of a quote with a position that shows its tax
// treatment, so advance and remainder positions keep the quote's tax case.
type quoteGroup struct {
	Key      finalKey
	Percent  decimal.Decimal
	Net, Tax decimal.Decimal
	Template model.InvoiceLine
}

func (g quoteGroup) gross() decimal.Decimal { return g.Net.Add(g.Tax) }

var hundred = decimal.NewFromInt(100)

// billedQuote reads a quote that can be billed and the tax groups of its totals.
func (s *InvoiceService) billedQuote(id string) (model.Quote, []quoteGroup, error) {
	q, err := s.store.Quote(id)
	if err != nil {
		return q, nil, err
	}
	if q.Status == "converted" {
		return q, nil, errors.New("Das Angebot wurde bereits in eine Rechnung umgewandelt.")
	}
	if q.Status != "accepted" {
		return q, nil, errors.New("Das Angebot ist noch nicht angenommen. Markiere es zuerst als angenommen.")
	}
	c, err := s.quoteIssuer(q)
	if err != nil {
		return q, nil, err
	}
	d := quoteInvoiceDraft(q)
	inv, err := s.engine.Build(d, c)
	if err != nil {
		return q, nil, fmt.Errorf("Das Angebot lässt sich nicht berechnen: %w", err)
	}
	return q, quoteGroups(d, inv), nil
}

// quoteGroups lists the tax groups of a built quote, highest rate first.
func quoteGroups(d model.InvoiceDraft, inv *einvoice.Invoice) []quoteGroup {
	templates := map[finalKey]model.InvoiceLine{}
	for _, line := range d.Lines {
		tax, err := model.LineTax(d, line)
		if err != nil {
			continue
		}
		rate, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(tax.Rate), ",", "."))
		if err != nil {
			continue
		}
		key := finalKey{tax.Category, rate.StringFixed(2)}
		if _, ok := templates[key]; !ok {
			templates[key] = line
		}
	}
	out := []quoteGroup{}
	for _, t := range inv.TradeTaxes {
		key := finalKey{t.CategoryCode, t.Percent.StringFixed(2)}
		template, ok := templates[key]
		if !ok {
			template = model.InvoiceLine{TaxCategory: t.CategoryCode, TaxRate: t.Percent.String()}
		}
		out = append(out, quoteGroup{Key: key, Percent: t.Percent, Net: t.BasisAmount, Tax: t.CalculatedAmount, Template: template})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Percent.GreaterThan(out[j].Percent) })
	return out
}

// PlanQuoteAdvance works out an advance invoice over a share of an accepted
// quote without saving anything.
func (s *InvoiceService) PlanQuoteAdvance(id string, request QuoteAdvanceRequest) (QuoteAdvancePlan, error) {
	plan, _, err := s.quoteAdvance(id, request)
	return plan, err
}

// CreateQuoteAdvance creates the draft of the advance invoice. It names its
// quote, so the quote counts it towards its billing.
func (s *InvoiceService) CreateQuoteAdvance(id string, request QuoteAdvanceRequest) (model.InvoiceView, error) {
	recordUse("angebot_anzahlung")
	_, d, err := s.quoteAdvance(id, request)
	if err != nil {
		return model.InvoiceView{}, err
	}
	view, err := s.view(d, false)
	if err != nil {
		return view, err
	}
	saved, err := s.store.AddQuoteAdvance(id, view.Draft, view.Totals.Gross)
	if err != nil {
		return view, err
	}
	view.Draft = saved
	return view, nil
}

// quoteAdvance builds the plan and the draft of an advance invoice. The amounts
// come from the invoice engine, so the plan shows what the invoice will state.
func (s *InvoiceService) quoteAdvance(id string, request QuoteAdvanceRequest) (QuoteAdvancePlan, model.InvoiceDraft, error) {
	q, groups, err := s.billedQuote(id)
	if err != nil {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, err
	}
	quoteNet, quoteGross := decimal.Zero, decimal.Zero
	for _, g := range groups {
		quoteNet, quoteGross = quoteNet.Add(g.Net), quoteGross.Add(g.gross())
	}
	if !quoteGross.IsPositive() {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Das Angebot hat keinen Betrag, von dem eine Anzahlung abginge.")
	}
	value, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(request.Value), ",", "."))
	if err != nil || !value.IsPositive() {
		if request.Mode == "amount" {
			return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Gib den Betrag der Anzahlung an.")
		}
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Gib den Anteil der Anzahlung in Prozent an.")
	}
	var nets []decimal.Decimal
	label := ""
	switch request.Mode {
	case "percent":
		if value.GreaterThan(hundred) {
			return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Die Anzahlung kann höchstens 100 % des Angebots sein.")
		}
		nets = percentNets(groups, value)
		label = strings.ReplaceAll(value.String(), ".", ",") + " % "
	case "amount":
		value = value.Round(2)
		if value.GreaterThan(quoteGross) {
			return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Die Anzahlung darf nicht höher sein als das Angebot.")
		}
		nets = amountNets(groups, value, quoteGross)
	default:
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Wähle, wie hoch die Anzahlung ist.")
	}
	advances, err := s.store.QuoteAdvances(id)
	if err != nil {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, err
	}
	earlier := decimal.Zero
	for _, a := range advances[id] {
		if gross, err := decimal.NewFromString(a.Gross); err == nil {
			earlier = earlier.Add(gross)
		}
	}

	description := fmt.Sprintf("Anzahlung %sgemäß Angebot %s vom %s", label, q.Number, model.FormatDay(q.Document.IssueDate))
	d := advanceDraftOf(q)
	for i, g := range groups {
		if !nets[i].IsPositive() {
			continue
		}
		line := model.InvoiceLine{ID: fmt.Sprint(len(d.Lines) + 1), Name: description, Quantity: "1", Unit: "C62", UnitPrice: nets[i].StringFixed(2),
			TaxRate: g.Template.TaxRate, TaxCategory: g.Template.TaxCategory, TaxTreatment: g.Template.TaxTreatment,
			ExemptionCode: g.Template.ExemptionCode, ExemptionReason: g.Template.ExemptionReason}
		if len(groups) > 1 {
			line.Description = quoteGroupLabel(g.Key)
		}
		d.Lines = append(d.Lines, line)
	}
	if len(d.Lines) == 0 {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, errors.New("Die Anzahlung ist zu klein für eine Rechnung.")
	}
	c, err := s.store.Company()
	if err != nil {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, err
	}
	preview := d
	preview.Number = "PREVIEW"
	inv, err := s.engine.Build(preview, c)
	if err != nil {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, fmt.Errorf("Die Anzahlung lässt sich nicht berechnen: %w", err)
	}
	totals := engineTotals(inv)
	if earlier.Add(inv.GrandTotal).GreaterThan(quoteGross) {
		return QuoteAdvancePlan{}, model.InvoiceDraft{}, fmt.Errorf("Die Anzahlung ist höher als der Rest des Angebots. Offen sind noch %s.", germanAmount(quoteGross.Sub(earlier).StringFixed(2), q.Document.Currency))
	}
	plan := QuoteAdvancePlan{Description: description, QuoteNet: quoteNet.StringFixed(2), QuoteGross: quoteGross.StringFixed(2), Earlier: earlier.StringFixed(2),
		Net: totals.Net, Tax: totals.Tax, Gross: totals.Gross, Groups: []QuoteAdvanceGroup{}}
	built := quoteGroups(d, inv)
	for _, g := range groups {
		item := QuoteAdvanceGroup{Category: g.Key.Category, Rate: g.Percent.String(), QuoteNet: g.Net.StringFixed(2), Net: "0.00", Tax: "0.00", Gross: "0.00"}
		for _, b := range built {
			if b.Key == g.Key {
				item.Net, item.Tax, item.Gross = b.Net.StringFixed(2), b.Tax.StringFixed(2), b.gross().StringFixed(2)
			}
		}
		plan.Groups = append(plan.Groups, item)
	}
	return plan, d, nil
}

func engineTotals(inv *einvoice.Invoice) model.Totals {
	return model.Totals{Net: inv.TaxBasisTotal.StringFixed(2), Tax: inv.TaxTotal.StringFixed(2), Gross: inv.GrandTotal.StringFixed(2)}
}

// percentNets takes the share of each group's net amount, rounded to the cent.
// The Umsatzsteuer on it follows per group, as on any invoice.
func percentNets(groups []quoteGroup, percent decimal.Decimal) []decimal.Decimal {
	out := make([]decimal.Decimal, len(groups))
	for i, g := range groups {
		out[i] = g.Net.Mul(percent).Div(hundred).Round(2)
	}
	return out
}

// amountNets splits a gross amount over the groups like the quote's gross and
// finds the net amounts whose gross, Umsatzsteuer rounded per group, adds up
// to it. Not every gross amount can arise from a net one (19 % of one cent
// more can add two cents); then the nearest one does.
func amountNets(groups []quoteGroup, gross, quoteGross decimal.Decimal) []decimal.Decimal {
	targets := splitCents(gross, groups, quoteGross)
	nets := make([]decimal.Decimal, len(groups))
	for i, g := range groups {
		nets[i] = netFor(targets[i], g.Percent)
	}
	sum := func() decimal.Decimal {
		total := decimal.Zero
		for i, g := range groups {
			total = total.Add(grossOf(nets[i], g.Percent))
		}
		return total
	}
	// The rounding of each group can leave the total a cent off; another cent in
	// one group usually closes the gap.
	cent := decimal.New(1, -2)
	for step := 1; step <= 3 && !sum().Equal(gross); step++ {
		for i := range groups {
			for _, sign := range []int64{1, -1} {
				before := nets[i]
				nets[i] = before.Add(cent.Mul(decimal.NewFromInt(sign * int64(step))))
				if !nets[i].IsNegative() && sum().Equal(gross) {
					return nets
				}
				nets[i] = before
			}
		}
	}
	return nets
}

// splitCents divides an amount like the groups' gross amounts, to the cent,
// giving the cents left by rounding down to the largest remainders.
func splitCents(amount decimal.Decimal, groups []quoteGroup, total decimal.Decimal) []decimal.Decimal {
	out := make([]decimal.Decimal, len(groups))
	rest := amount
	type remainder struct {
		index int
		value decimal.Decimal
	}
	remainders := []remainder{}
	for i, g := range groups {
		exact := amount.Mul(g.gross()).Div(total)
		out[i] = exact.RoundFloor(2)
		rest = rest.Sub(out[i])
		remainders = append(remainders, remainder{i, exact.Sub(out[i])})
	}
	sort.SliceStable(remainders, func(a, b int) bool { return remainders[a].value.GreaterThan(remainders[b].value) })
	cent := decimal.New(1, -2)
	for k := 0; rest.IsPositive() && k < len(remainders); k++ {
		out[remainders[k].index] = out[remainders[k].index].Add(cent)
		rest = rest.Sub(cent)
	}
	return out
}

// grossOf is a net amount with its Umsatzsteuer, rounded as the engine does.
func grossOf(net, percent decimal.Decimal) decimal.Decimal {
	return net.Add(net.Mul(percent).Div(hundred).Round(2))
}

// netFor finds the net amount whose gross comes closest to the target.
func netFor(target, percent decimal.Decimal) decimal.Decimal {
	start := target.Mul(hundred).Div(hundred.Add(percent)).Round(2)
	best, bestDiff := start, grossOf(start, percent).Sub(target).Abs()
	cent := decimal.New(1, -2)
	for step := int64(-3); step <= 3; step++ {
		n := start.Add(cent.Mul(decimal.NewFromInt(step)))
		if n.IsNegative() {
			continue
		}
		if diff := grossOf(n, percent).Sub(target).Abs(); diff.LessThan(bestDiff) {
			best, bestDiff = n, diff
		}
	}
	return best
}

func quoteGroupLabel(k finalKey) string {
	if k.Category == "S" {
		rate, _ := decimal.NewFromString(k.Rate)
		return "Leistungen mit " + strings.ReplaceAll(rate.String(), ".", ",") + " % Umsatzsteuer"
	}
	return "Leistungen ohne Umsatzsteuer"
}

// advanceDraftOf starts an advance invoice from the quote: same customer, tax
// case and format, dated today, positions still to come. The day of the supply
// stays as the quote plans it; the user enters it otherwise.
func advanceDraftOf(q model.Quote) model.InvoiceDraft {
	d := model.WithoutModuleLinks(q.Document)
	d.ID, d.Number, d.AutomaticNumber, d.Kind, d.Status = "", "", true, "invoice", "draft"
	d.AdvancePayment = true
	d.IssuerSnapshot = nil
	if d.Profile == "" {
		d.Profile, d.Syntax = "facturx-en16931", "cii"
	}
	d.CorrectsInvoiceID, d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate, d.CorrectionReason = "", "", "", ""
	d.FinalBilling, d.PrepaidAmount, d.SourceTaxes = nil, "", nil
	d.SuppliedOn, d.SuppliedRecordedAt, d.MarkedSentAt = "", "", ""
	d.RecurringID, d.RecurringName = "", ""
	d.IssueDate, d.PaymentReference, d.Notes = time.Now().Format(time.DateOnly), "", ""
	d.DueDate = dueFromToday(d.Customer)
	d.Lines, d.Adjustments = nil, nil
	return d
}

func dueFromToday(c model.Customer) string {
	days := 14
	if c.PaymentTermDays != nil {
		days = *c.PaymentTermDays
	}
	return time.Now().AddDate(0, 0, days).Format(time.DateOnly)
}

// QuoteRemainder lists what the invoice over the rest of a partly billed quote
// deducts and the supply the quote states per tax group.
func (s *InvoiceService) QuoteRemainder(id string) (QuoteRemainder, error) {
	_, out, err := s.quoteRemainder(id)
	return out, err
}

func (s *InvoiceService) quoteRemainder(id string) (model.Quote, QuoteRemainder, error) {
	q, groups, err := s.billedQuote(id)
	if err != nil {
		return q, QuoteRemainder{}, err
	}
	all, err := s.store.QuoteAdvances(id)
	if err != nil {
		return q, QuoteRemainder{}, err
	}
	own := map[string]bool{}
	for _, a := range all[id] {
		if a.Status == "draft" {
			return q, QuoteRemainder{}, errors.New("Eine Anzahlungsrechnung zu diesem Angebot ist noch ein Entwurf. Stell sie aus oder lösche sie, bevor du die Restrechnung schreibst.")
		}
		own[a.ID] = true
	}
	if len(own) == 0 {
		return q, QuoteRemainder{}, errors.New("Das Angebot hat keine Anzahlung. Schreib die Rechnung über das ganze Angebot.")
	}
	options, err := s.remainderOptions(q.Document.Customer, q.Document.Currency, "")
	if err != nil {
		return q, QuoteRemainder{}, err
	}
	out := QuoteRemainder{Advances: []RemainderAdvance{}, Totals: []RemainderTotal{}}
	for _, o := range options {
		if own[o.ID] {
			out.Advances = append(out.Advances, o)
		}
	}
	if len(out.Advances) == 0 {
		return q, out, errors.New("Die Anzahlungen dieses Angebots hat schon eine andere Rechnung abgerechnet.")
	}
	for _, g := range groups {
		out.Totals = append(out.Totals, RemainderTotal{Category: g.Key.Category, Rate: g.Percent.String(), Net: g.Net.StringFixed(2)})
	}
	return q, out, nil
}

// QuoteRemainderDraft creates the invoice over what the advances leave of the
// quote. The totals are the whole supply per tax group: the quote's, or what
// the user changed them to. The quote then counts as converted.
func (s *InvoiceService) QuoteRemainderDraft(id string, totals []RemainderTotal) (model.InvoiceView, error) {
	recordUse("angebot_restrechnung")
	q, remainder, err := s.quoteRemainder(id)
	if err != nil {
		return model.InvoiceView{}, err
	}
	ids := make([]string, 0, len(remainder.Advances))
	for _, a := range remainder.Advances {
		ids = append(ids, a.ID)
	}
	draft, err := s.remainderDraft(ids, totals)
	if err != nil {
		return model.InvoiceView{}, err
	}
	return s.quoteRemainderInvoice(q, draft)
}

// quoteRemainderInvoice keeps the tax case of the quote's positions on the
// remainder and links it to the quote in the same step as it is saved.
func (s *InvoiceService) quoteRemainderInvoice(q model.Quote, draft model.InvoiceDraft) (model.InvoiceView, error) {
	if c, err := s.quoteIssuer(q); err == nil {
		d := quoteInvoiceDraft(q)
		if inv, err := s.engine.Build(d, c); err == nil {
			templates := map[finalKey]model.InvoiceLine{}
			for _, g := range quoteGroups(d, inv) {
				templates[g.Key] = g.Template
			}
			for i, line := range draft.Lines {
				rate, err := decimal.NewFromString(line.TaxRate)
				if err != nil {
					continue
				}
				if t, ok := templates[finalKey{line.TaxCategory, rate.StringFixed(2)}]; ok {
					draft.Lines[i].TaxTreatment, draft.Lines[i].ExemptionCode, draft.Lines[i].ExemptionReason = t.TaxTreatment, t.ExemptionCode, t.ExemptionReason
					draft.Lines[i].TaxRate, draft.Lines[i].TaxCategory = t.TaxRate, t.TaxCategory
				}
			}
		}
	}
	draft.Notes = fmt.Sprintf("Gemäß Angebot %s vom %s.", q.Number, model.FormatDay(q.Document.IssueDate))
	view, err := s.view(draft, false)
	if err != nil {
		return view, err
	}
	saved, err := s.store.ConvertQuote(q.ID, view.Draft, view.Totals.Gross)
	if err != nil {
		return view, err
	}
	return s.OpenInvoice(saved.ID)
}

// withQuoteBilling adds the advance invoices of a quote, what they leave of it
// and the derived status.
func withQuoteBilling(status, gross string, advances []model.QuoteAdvance) (string, []model.QuoteAdvance, string) {
	if status == "converted" || len(advances) == 0 {
		return status, advances, ""
	}
	rest, err := decimal.NewFromString(gross)
	if err != nil {
		return model.BilledQuoteStatus(status, len(advances)), advances, ""
	}
	for _, a := range advances {
		if v, err := decimal.NewFromString(a.Gross); err == nil {
			rest = rest.Sub(v)
		}
	}
	return model.BilledQuoteStatus(status, len(advances)), advances, decimal.Max(decimal.Zero, rest).StringFixed(2)
}
