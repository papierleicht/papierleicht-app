// Package service is the business logic of papierleicht: what the desktop
// app offers through its window and a server through its API.
//
// It knows no user interface. What only a desktop can do, opening a file in
// the system's viewer or the online banking, comes in through Host and Bank;
// where they are missing, the services say so instead of failing.
package service

import (
	"slices"
	"time"
)

// Host is what the program around the services offers.
type Host interface {
	// OpenFile shows a file or folder in the system's viewer.
	OpenFile(path string) error
}

// SetHost connects the services to the program around them. Without a host,
// opening files is refused with a message.
//
//wails:ignore
func (s *InvoiceService) SetHost(h Host) { s.host = h }

// UseRecorder counts that a function was used, for the anonymous usage
// statistics of the desktop. It does nothing unless a program sets it.
var UseRecorder = func(feature string) {}

func recordUse(name string) { UseRecorder(name) }

// StatisticsOff deletes what the usage statistics kept, called as soon as
// "Bei der Verbesserung helfen" is saved off.
var StatisticsOff = func() {}

// Version is the running program, noted in the change log and in exports.
var Version = "dev"

// AnchorPublicKey is the key that checks the signed receipts of the change
// log, named in the read-me of an audit export.
var AnchorPublicKey = ""

// RetiredAnchorKeys are the keys from before a key change. The export names
// them, so receipts they signed until then are not taken for forged.
var RetiredAnchorKeys []RetiredAnchorKey

// RetiredAnchorKey is a base64 key and the time its use ended.
type RetiredAnchorKey struct {
	Key   string
	Until time.Time
}

// retiredKeysOf are the replaced keys these receipts may carry; a package
// without such receipts does not mention them.
func retiredKeysOf(receipts [][]string) []RetiredAnchorKey {
	out := []RetiredAnchorKey{}
	for _, k := range RetiredAnchorKeys {
		if slices.ContainsFunc(receipts, func(row []string) bool {
			at, err := time.Parse(time.RFC3339, row[2])
			return err == nil && at.Before(k.Until)
		}) {
			out = append(out, k)
		}
	}
	return out
}

// Day is the last day receipts carry this key.
func (k RetiredAnchorKey) Day() string {
	return k.Until.UTC().Add(-time.Nanosecond).Format("02.01.2006")
}
