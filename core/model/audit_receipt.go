package model

import (
	"errors"
	"time"
)

// ErrReplacedKey comes with a receipt signed by a key that was replaced since.
// The key may have become known, so the receipt no longer confirms anything;
// it is no sign of changed data either.
var ErrReplacedKey = errors.New("receipt signed with a replaced key")

// AuditReceipt is the account server's signed note about the change log.
type AuditReceipt struct {
	Receipt string    `json:"receipt"`
	At      time.Time `json:"at"`
}

// StoredAuditReceipt is one entry of the server's list of receipts.
type StoredAuditReceipt struct {
	DeviceID string    `json:"deviceId"`
	Seq      int64     `json:"seq"`
	Hash     string    `json:"hash"`
	At       time.Time `json:"at"`
	Receipt  string    `json:"receipt"`
}

// AuditAnchorClaim is what a receipt states: at this time, a customer's
// change log ended in this hash. The server sees no content, but a log
// rewritten later no longer matches the receipts given earlier or the
// server's own list of them.
type AuditAnchorClaim struct {
	Subject string `json:"sub"`
	Seq     int64  `json:"seq"`
	Hash    string `json:"hash"`
	At      int64  `json:"at"`
}
