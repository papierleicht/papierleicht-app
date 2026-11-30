package service

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"unicode"
)

// newImportID names one CSV import.
func newImportID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "imp-" + hex.EncodeToString(b)
}

// umlauts writes umlauts the way they are typed without them.
var umlauts = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")

// compactText keeps letters and digits in lower case, so that a purpose
// wrapped or spaced differently by another export, or a name typed with
// "ue" for "ü", still compares equal.
func compactText(s string) string {
	s = umlauts.Replace(strings.ToLower(s))
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// bookingAccounts maps the ID of a retrieved account to its IBAN, so that a
// CSV import filed under that IBAN counts as the same account.
func (s *InvoiceService) bookingAccounts() map[string]string {
	out := map[string]string{}
	if s.bank == nil {
		return out
	}
	accounts, err := s.bank.Accounts()
	if err != nil {
		return out
	}
	for _, a := range accounts {
		out[a.ID] = a.IBAN
	}
	return out
}

// accountKey names the account of a booking the same way for FinTS and CSV.
func bookingAccountKey(b PaymentBooking, ibans map[string]string) string {
	if iban := ibans[b.AccountID]; b.Source == "bank" && iban != "" {
		return compactText(iban)
	}
	return compactText(b.AccountID)
}

// likelySame tells whether two bookings of one account describe the same bank
// transaction although the files differ in details: another export format of
// the same bank, a purpose wrapped differently, CSV next to FinTS. Date,
// amount and currency must be equal; the texts only need to agree where both
// have them.
func likelySame(a, b PaymentBooking) bool {
	x, y := a.Data, b.Data
	if x.BookingDate != y.BookingDate || x.Amount != y.Amount || !strings.EqualFold(x.Currency, y.Currency) {
		return false
	}
	ia, ib := compactText(x.CounterpartyIBAN), compactText(y.CounterpartyIBAN)
	if ia != "" && ib != "" {
		return ia == ib
	}
	na, nb := compactText(x.CounterpartyName), compactText(y.CounterpartyName)
	if na != "" && nb != "" && na != nb {
		return false
	}
	pa, pb := compactText(x.Description), compactText(y.Description)
	if pa == "" || pb == "" {
		return true
	}
	// One export may cut the purpose short or put the booking text in front.
	return strings.Contains(pa, pb) || strings.Contains(pb, pa) || na != "" && na == nb
}

// sameImport tells whether two CSV bookings came from the same file. Equal
// lines in one file are separate payments, say two equal card payments on
// one day; across files they are the same payment imported twice.
func sameImport(a, b PaymentBooking) bool {
	return a.Source == "csv" && b.Source == "csv" && a.Import != "" && a.Import == b.Import
}

// bookingTwins finds bookings that repeat an earlier one. The value is the
// ID of the booking that stays. A CSV booking is the copy when the other one
// came from FinTS; two FinTS bookings are never copies of each other, the
// bank reports each payment once.
func bookingTwins(rows []PaymentBooking, ibans map[string]string) map[string]string {
	twins := map[string]string{}
	// An original stands for one copy per import: two equal lines in a later
	// file are two copies only when the earlier file had them twice as well.
	claimed := map[string]bool{}
	byKey := map[string][]int{}
	for i, b := range rows {
		k := bookingAccountKey(b, ibans) + "|" + b.Data.BookingDate
		byKey[k] = append(byKey[k], i)
	}
	for _, group := range byKey {
		for _, i := range group {
			dup := rows[i]
			if dup.Source != "csv" {
				continue
			}
			// FinTS first, then the earlier import.
			best := -1
			for _, j := range group {
				other := rows[j]
				if j == i || twins[other.ID] != "" || claimed[other.ID+"|"+dup.Import] || sameImport(dup, other) || !likelySame(dup, other) {
					continue
				}
				if other.Source == "csv" && j > i {
					continue
				}
				if best < 0 || other.Source == "bank" && rows[best].Source != "bank" {
					best = j
				}
			}
			if best >= 0 {
				twins[dup.ID] = rows[best].ID
				claimed[rows[best].ID+"|"+dup.Import] = true
			}
		}
	}
	return twins
}
