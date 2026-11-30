package model

// Ways a payment was made. A payment records one of them; entries from
// before the field existed have none, and the store derives it (see
// store.PaymentCash). PaymentOffset is a payment settled against a claim or
// a service in return: no money changed hands, but the amount counts as paid
// on its date like any other payment.
const (
	PaymentCash    = "cash"
	PaymentNonCash = "noncash"
	PaymentOffset  = "offset"
)

// MeansCash is the payment means code for cash (UNTDID 4461, BT-81).
const MeansCash = "10"
