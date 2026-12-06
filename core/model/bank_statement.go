package model

import "strings"

// BankStatement is a statement of the bank, kept as the PDF the bank issued.
// It is a receipt in its own right: the bookings the app reads by CSV or
// FinTS only copy what it says.
type BankStatement struct {
	// ID is the SHA-256 of the file.
	ID string `json:"id"`
	// Account is the IBAN (or the label of a CSV import), written as
	// NormalizeStatementAccount does.
	Account  string `json:"account"`
	From     string `json:"from"`
	To       string `json:"to"`
	Filename string `json:"filename"`
	Size     int    `json:"size"`
	// Source is BankStatementUpload or BankStatementFinTS.
	Source string `json:"source"`
	// BankYear and BankNumber identify a statement fetched by FinTS.
	BankYear   int    `json:"bankYear,omitempty"`
	BankNumber int    `json:"bankNumber,omitempty"`
	AddedAt    string `json:"addedAt"`
	// Withdrawn is set when the user took a wrongly filed statement back.
	// The file stays; it just no longer counts for its months.
	Withdrawn *BankStatementWithdrawal `json:"withdrawn,omitempty"`
}

// BankStatementWithdrawal says when and why a statement was taken back.
type BankStatementWithdrawal struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

const (
	BankStatementUpload = "upload"
	BankStatementFinTS  = "fints"
)

// BankStatementAccount lists the statements of one account and the months
// of its bookings that no statement covers yet.
type BankStatementAccount struct {
	Account    string          `json:"account"`
	Statements []BankStatement `json:"statements"`
	// Missing are months ("2026-10") from the first booking up to the last
	// complete month, newest first.
	Missing []string `json:"missing"`
}

// NormalizeStatementAccount writes an IBAN or a CSV account label the way
// the bookings of a CSV import carry it: without spaces, in capitals.
func NormalizeStatementAccount(account string) string {
	return strings.ToUpper(strings.Join(strings.Fields(account), ""))
}
