package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The EÜR year of an Umsatzsteuer payment or refund (§ 11 Abs. 2 Satz 2 EStG).
// A Voranmeldung is a regularly recurring payment: when it is paid and due in
// the ten days around New Year, it counts for the year it belongs to. Both
// must hold: a late payment for October on 5 January counts for the new year.
// The statutory due date counts even on a weekend (BFH X R 44/16). A tax
// office that collects by Lastschrift is paid on the due date when the account
// is covered (§ 224 Abs. 2 Nr. 3 AO), even if the debit is booked later.

// vatPeriodNamed reads the period a payment is for from its purpose, as the
// Finanzkassen and banks write it: "UMS.ST DEZ.26", "UMS.ST 12.26", "USt 11/2026",
// "UMS.ST 4VJ.26", "USt IV/26", "USt Q4 2026", "Umsatzsteuer 4. Quartal 2026".
var (
	vatPeriodMonth   = regexp.MustCompile(`(?i)(?:ums\.?\s?st|\bust|umsatzsteuer\w*)\W{0,3}(?:vz\W{0,3})?(?:(0?[1-9]|1[0-2])\s?[./]|(jan|feb|m(?:rz|är|ae?r)|apr|mai|jun|jul|aug|sep|okt|nov|dez)[a-zä]*\.?)\s?(20\d\d|\d\d)\b`)
	monthNames       = map[string]int{"jan": 1, "feb": 2, "mrz": 3, "mär": 3, "mar": 3, "maer": 3, "apr": 4, "mai": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "okt": 10, "nov": 11, "dez": 12}
	vatPeriodQuarter = regexp.MustCompile(`(?i)(?:ums\.?\s?st|\bust|umsatzsteuer\w*)\W{0,3}(?:vz\W{0,3})?(?:([1-4])\.?\s?(?:vj|quartal|q)|q\s?([1-4])|(iv|i{1,3})\s?/)\W{0,3}(20\d\d|\d\d)\b`)
	// A direct debit names itself, its mandate or the creditor ID of the
	// tax office (DE..ZZZ..).
	directDebit = regexp.MustCompile(`(?i)lastschrift|\bmandat|\bmref\b|gl(?:ä|ae)ubiger|\bDE\d{2}ZZZ\d{8,11}\b`)
	// A transfer says so as well; then the booking date counts.
	transfer = regexp.MustCompile(`(?i)(?:ü|ue)berweisung|dauerauftrag`)
)

// vatPeriod is a Voranmeldungszeitraum: a month (1–12) or a quarter (1–4).
type vatPeriod struct {
	year, month, quarter int
}

func twoDigitYear(s string) int {
	if len(s) == 2 {
		s = "20" + s
	}
	y, _ := strconv.Atoi(s)
	return y
}

// namedVATPeriod is the period a purpose names, if it names exactly one.
func namedVATPeriod(text string) (vatPeriod, bool) {
	if m := vatPeriodQuarter.FindStringSubmatch(text); m != nil {
		q := 0
		switch {
		case m[1] != "":
			q, _ = strconv.Atoi(m[1])
		case m[2] != "":
			q, _ = strconv.Atoi(m[2])
		default:
			q = map[string]int{"i": 1, "ii": 2, "iii": 3, "iv": 4}[strings.ToLower(m[3])]
		}
		return vatPeriod{year: twoDigitYear(m[4]), quarter: q}, q != 0
	}
	if m := vatPeriodMonth.FindStringSubmatch(text); m != nil {
		month, _ := strconv.Atoi(m[1])
		if m[2] != "" {
			month = monthNames[strings.ToLower(m[2])]
		}
		return vatPeriod{year: twoDigitYear(m[3]), month: month}, month != 0
	}
	return vatPeriod{}, false
}

// due is the statutory due date of the period's Voranmeldung, one month later
// with Dauerfristverlängerung.
func (p vatPeriod) due(extension bool) string {
	last := p.month
	if p.quarter != 0 {
		last = p.quarter * 3
	}
	months := 1
	if extension {
		months = 2
	}
	return time.Date(p.year, time.Month(last+months), 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// aroundNewYear reports whether date lies in the ten days before or after the
// turn from year to year+1.
func aroundNewYear(date string, year int) bool {
	return date >= fmt.Sprintf("%d-12-22", year) && date <= fmt.Sprintf("%d-01-10", year+1)
}

// lateDebit: a debit for the period due on 10 January may be booked a
// few banking days later.
func lateDebit(date string, year int) bool {
	return date > fmt.Sprintf("%d-01-10", year) && date <= fmt.Sprintf("%d-01-20", year)
}

// vatYear is the EÜR year of a VAT share of a booking, with a note when it is
// not the year of the booking. ask is set when the app cannot tell: a payment
// booked from 11 to 20 January that may be a Lastschrift due on 10 January.
func vatYear(b PaymentBooking, x bookingShare, frequency string, extension bool) (year int, note string, ask bool) {
	date := b.Data.BookingDate
	booked := yearOf(date)
	if x.TaxYear != 0 {
		if x.TaxYear != booked {
			note = "zählt laut deiner Angabe für " + strconv.Itoa(x.TaxYear)
		}
		return x.TaxYear, note, false
	}
	paid := x.Amount.IsNegative()
	text := b.Data.Type + " " + b.Data.Description
	period, named := namedVATPeriod(b.Data.Description)
	// The period it is for decides: due and paid around the same New Year.
	if named && period.year >= booked-1 && period.year <= booked {
		due := period.due(extension)
		turn := booked - 1
		if date >= fmt.Sprintf("%d-12-22", booked) {
			turn = booked
		}
		if period.year == turn && aroundNewYear(due, turn) {
			switch {
			case aroundNewYear(date, turn) && booked != turn:
				return turn, "10-Tage-Regel: zählt für " + strconv.Itoa(turn), false
			case paid && due == fmt.Sprintf("%d-01-10", booked) && lateDebit(date, booked):
				if directDebit.MatchString(text) {
					return turn, "Lastschrift, fällig am 10.01.: zählt für " + strconv.Itoa(turn), false
				}
				return booked, "", !transfer.MatchString(text)
			}
		}
		return booked, "", false
	}
	// No period named: the settings say which Voranmeldung is due on 10 January.
	if !tenDayRuleApplies(frequency, extension) {
		return booked, "", false
	}
	switch {
	case date >= fmt.Sprintf("%d-01-01", booked) && date <= fmt.Sprintf("%d-01-10", booked):
		return booked - 1, "10-Tage-Regel: zählt für " + strconv.Itoa(booked-1), false
	case paid && lateDebit(date, booked):
		if directDebit.MatchString(text) {
			return booked - 1, "Lastschrift, fällig am 10.01.: zählt für " + strconv.Itoa(booked-1), false
		}
		return booked, "", !transfer.MatchString(text)
	}
	return booked, "", false
}
