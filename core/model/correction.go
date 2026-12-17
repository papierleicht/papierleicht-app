package model

import "github.com/shopspring/decimal"

// Purposes of a correction, chosen in "Stornieren oder korrigieren" on an
// issued invoice. Each one decides the name of the new document and, for a
// credit note, the Voranmeldungszeitraum of its tax (see CorrectionReason).
const (
	// PurposeCancel takes the invoice back in full: a Stornorechnung.
	PurposeCancel = "cancel"
	// PurposeReduce lowers the amount: a Rechnungskorrektur with a ground.
	PurposeReduce = "reduce"
	// PurposeCharge bills what was missing: a new invoice, the Nachberechnung.
	PurposeCharge = "charge"
	// PurposeReplace cancels a faulty invoice for a new one: a Stornorechnung
	// issued together with the invoice that replaces it.
	PurposeReplace = "replace"
)

// Grounds of a Rechnungskorrektur.
const (
	GroundDiscount = "discount"
	GroundReturn   = "return"
	GroundDropped  = "dropped"
	GroundOther    = "other"
)

var groundLabels = map[string]string{
	GroundDiscount: "Preisnachlass",
	GroundReturn:   "Rückgabe",
	GroundDropped:  "Entfallene Leistung",
	GroundOther:    "Anderer Grund",
}

// GroundLabel is the German name of a ground, empty for none.
func GroundLabel(ground string) string { return groundLabels[ground] }

// NormalizeCorrectionPurpose keeps a purpose that fits the kind: a charge on an
// invoice, the others on a credit note. A ground only goes with a reduction.
func NormalizeCorrectionPurpose(d InvoiceDraft) (purpose, ground string) {
	switch {
	case d.Kind == "credit-note" && (d.CorrectionPurpose == PurposeCancel || d.CorrectionPurpose == PurposeReduce || d.CorrectionPurpose == PurposeReplace):
		purpose = d.CorrectionPurpose
	case (d.Kind == "" || d.Kind == "invoice") && d.CorrectionPurpose == PurposeCharge && d.PrecedingInvoiceNumber != "":
		purpose = d.CorrectionPurpose
	}
	if purpose == PurposeReduce && groundLabels[d.CorrectionGround] != "" {
		ground = d.CorrectionGround
	}
	return purpose, ground
}

// SetsOffPreceding keeps the answer "not paid yet" only where it applies: a
// credit note to an invoice that is not in the app.
func SetsOffPreceding(d InvoiceDraft) bool {
	return d.SetOffPreceding && d.Kind == "credit-note" && d.CorrectsInvoiceID == "" && d.PrecedingInvoiceNumber != ""
}

// LegacyPurpose names a credit note saved before purposes existed by its
// amount: the full amount of its invoice takes it back, less lowers it.
func LegacyPurpose(creditGross, originalGross string) string {
	credit, err1 := decimal.NewFromString(creditGross)
	original, err2 := decimal.NewFromString(originalGross)
	if err1 == nil && err2 == nil && !original.IsZero() && credit.Abs().GreaterThanOrEqual(original.Abs()) {
		return PurposeCancel
	}
	return PurposeReduce
}

// DocumentName names a document for its reader: the title on the sheet and in
// the PDF, file names and booking texts. The XML keeps its type code: a
// Stornorechnung and a Rechnungskorrektur are both credit notes (381).
func DocumentName(d InvoiceDraft) string {
	return KindName(d.Kind, d.CorrectionPurpose, d.AdvancePayment, d.FinalBilling != nil && d.FinalBilling.Mode == FinalModeRemainder)
}

// KindName is DocumentName from the parts a list knows.
func KindName(kind, purpose string, advance, remainder bool) string {
	switch kind {
	case "credit-note":
		if purpose == PurposeCancel || purpose == PurposeReplace {
			return "Stornorechnung"
		}
		return "Rechnungskorrektur"
	case "corrected-invoice":
		return "Berichtigte Rechnung"
	}
	switch {
	case advance:
		return "Anzahlungsrechnung"
	case remainder:
		return "Restrechnung"
	case purpose == PurposeCharge:
		return "Nachberechnung"
	}
	return "Rechnung"
}
