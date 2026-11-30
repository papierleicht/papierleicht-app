package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrBankAccountNotFound reports an account that is not known.
var ErrBankAccountNotFound = errors.New("Das Konto wurde nicht gefunden.")

// RemovedBankAccount reports what removing an account took with it.
type RemovedBankAccount struct {
	Name     string `json:"name"`
	IBAN     string `json:"iban"`
	Bookings int    `json:"bookings"`
	From     string `json:"from"`
	To       string `json:"to"`
	// ConnectionRemoved is set when it was the connection's last account.
	ConnectionRemoved bool `json:"connectionRemoved"`
}

// MaxBankAccountLabel is the longest name a user can give an account.
const MaxBankAccountLabel = 60

// NormalizeBankAccountLabel collapses white space and checks the length of
// the name a user gives an account.
func NormalizeBankAccountLabel(label string) (string, error) {
	label = strings.Join(strings.Fields(label), " ")
	if utf8.RuneCountInString(label) > MaxBankAccountLabel {
		return "", fmt.Errorf("Der Kontoname darf höchstens %d Zeichen lang sein.", MaxBankAccountLabel)
	}
	return label, nil
}
