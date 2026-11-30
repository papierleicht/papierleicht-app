package service

import "papierleicht.de/core/model"

// Bank is the online banking of a program, which the services read for
// balances and bookings. The desktop connects its FinTS banking; without a
// bank the services work with imported statements only.
type Bank interface {
	Accounts() ([]BankAccount, error)
	Bookings(accountID string) ([]BankBooking, error)
	// RemoveAccount deletes a retrieved account with its bookings, or
	// returns model.ErrBankAccountNotFound.
	RemoveAccount(accountID string) (model.RemovedBankAccount, error)
}

// BankAccount is an account of the online banking.
type BankAccount struct {
	ID            string
	IBAN          string
	AccountNumber string
	// Balance is the last booked balance the bank reported; nil if never fetched.
	Balance *BankBalance
}

// BankBalance is a booked balance in the currency's minor unit.
type BankBalance struct {
	Amount   int64
	Currency string
	Date     string
}

// BankBooking is one booking of an online account.
type BankBooking struct {
	ID        string
	AccountID string
	Data      BankTransaction
}

// BankTransaction is one booked transaction, from the bank or an imported
// statement. Amount is in the currency's minor unit (for EUR, cents); debits
// are negative. The JSON names match the stored payment data.
type BankTransaction struct {
	BookingDate        string `json:"booking_date"`
	ValueDate          string `json:"value_date,omitempty"`
	Amount             int64  `json:"amount"`
	Currency           string `json:"currency"`
	Type               string `json:"type,omitempty"`
	CustomerReference  string `json:"customer_reference,omitempty"`
	BankReference      string `json:"bank_reference,omitempty"`
	CounterpartyName   string `json:"counterparty_name,omitempty"`
	CounterpartyIBAN   string `json:"counterparty_iban,omitempty"`
	CounterpartyBankID string `json:"counterparty_bank_id,omitempty"`
	Description        string `json:"description,omitempty"`
}

// SetBank connects the online banking; nil disconnects it.
//
//wails:ignore
func (s *InvoiceService) SetBank(b Bank) { s.bank = b }
