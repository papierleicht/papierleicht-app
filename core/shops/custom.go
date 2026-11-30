package shops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"papierleicht.de/core/model"
)

// The papierleicht shop interface lets self-built shops connect: the app reads
// released orders and sends issued invoices back. The contract is described in
// docs/shop-schnittstelle.md. Unlike the other providers, which follow a
// platform's own API, every field here is defined by papierleicht.

const (
	CustomProvider       = "custom"
	customAPI            = "papierleicht-shop"
	customVersion        = "1"
	CapabilityReadOrders = "orders.read"
	CapabilityDocuments  = "documents.write"
	customPageSize       = 100
)

// IDs end up in URL paths, document numbers too: only characters that never
// need escaping and cannot form a path segment of their own.
var (
	customOrderID        = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
	CustomDocumentNumber = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	customSum            = regexp.MustCompile(`^[A-Fa-f0-9]{64}$`)
)

type customAddress struct {
	Street     string `json:"street"`
	Additional string `json:"additional"`
	Postcode   string `json:"postcode"`
	City       string `json:"city"`
	Country    string `json:"country"`
}

type customCustomer struct {
	ID        string        `json:"id"`
	Email     string        `json:"email"`
	FirstName string        `json:"first_name"`
	LastName  string        `json:"last_name"`
	Company   string        `json:"company"`
	Address   customAddress `json:"address"`
}

type customLine struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SKU         string `json:"sku"`
	Quantity    string `json:"quantity"`
	NetTotal    string `json:"net_total"`
	TaxRate     string `json:"tax_rate"`
	TaxTotal    string `json:"tax_total"`
}

type customAdjustment struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	NetAmount string `json:"net_amount"`
	TaxRate   string `json:"tax_rate"`
}

type customDocument struct {
	Type   string `json:"type"`
	Number string `json:"number"`
	SHA256 string `json:"sha256"`
	SentAt string `json:"sent_at"`
}

// customSentAt reads the time a shop sent a document to its customer. Anything
// but a plain RFC 3339 time counts as not sent.
func customSentAt(s string) string {
	value, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

type customOrder struct {
	ID              string             `json:"id"`
	Number          string             `json:"number"`
	CreatedAt       string             `json:"created_at"`
	UpdatedAt       string             `json:"updated_at"`
	Status          string             `json:"status"`
	PaidAt          *string            `json:"paid_at"`
	ReadyForInvoice bool               `json:"ready_for_invoice"`
	FulfilledOn     string             `json:"fulfilled_on"`
	Currency        string             `json:"currency"`
	Customer        customCustomer     `json:"customer"`
	Lines           []customLine       `json:"lines"`
	Adjustments     []customAdjustment `json:"adjustments"`
	Totals          struct {
		Gross string `json:"gross"`
		Tax   string `json:"tax"`
	} `json:"totals"`
	Documents []customDocument `json:"documents"`
}

type customPage struct {
	Orders     []customOrder `json:"orders"`
	NextCursor *string       `json:"next_cursor"`
}

func customHeaders(credentials Credentials) map[string]string {
	return map[string]string{"Authorization": "Bearer " + credentials.APIKey}
}

// CustomManifest reads and checks the self-description of a shop.
func (c *Client) CustomManifest(ctx context.Context, conn Connection, credentials Credentials) (manifest Manifest, resultErr error) {
	defer func() {
		if resultErr != nil {
			resultErr = &clientError{message: resultErr.Error()}
		}
	}()
	conn, err := NormalizeConnection(conn)
	if err != nil {
		return manifest, err
	}
	if conn.Provider != CustomProvider {
		return manifest, errors.New("Die Shop-Anbindung nutzt nicht die papierleicht-Schnittstelle.")
	}
	if err = ValidateCredentials(conn.Provider, credentials); err != nil {
		return manifest, err
	}
	if _, err = c.request(ctx, http.MethodGet, conn.URL, nil, customHeaders(credentials), nil, &manifest); err != nil {
		return manifest, err
	}
	if manifest.API != customAPI || !slices.Contains(manifest.Versions, customVersion) {
		return manifest, errors.New("Unter dieser Adresse antwortet keine papierleicht-Shop-Schnittstelle in Version 1.")
	}
	known := []string{}
	for _, capability := range manifest.Capabilities {
		if (capability == CapabilityReadOrders || capability == CapabilityDocuments) && !slices.Contains(known, capability) {
			known = append(known, capability)
		}
	}
	slices.Sort(known)
	manifest.Capabilities = known
	if !slices.Contains(known, CapabilityReadOrders) {
		return manifest, errors.New("Der Schlüssel darf keine Bestellungen lesen. Leg im Shop einen Schlüssel mit dem Recht „Bestellungen lesen“ an.")
	}
	return manifest, nil
}

func (c *Client) fetchCustom(ctx context.Context, conn Connection, credentials Credentials, since time.Time) ([]Order, error) {
	orders := []Order{}
	seen := map[string]bool{}
	cursor := ""
	for page := 1; page <= maxPages; page++ {
		u, _ := url.Parse(conn.URL + "/v1/orders")
		q := url.Values{"updated_since": {since.UTC().Format(time.RFC3339)}, "limit": {strconv.Itoa(customPageSize)}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		u.RawQuery = q.Encode()
		var batch customPage
		if _, err := c.request(ctx, http.MethodGet, u.String(), nil, customHeaders(credentials), nil, &batch); err != nil {
			return nil, err
		}
		for _, raw := range batch.Orders {
			if !customOrderID.MatchString(raw.ID) {
				return nil, errors.New("Der Shop hat eine Bestellung ohne gültige Kennung geliefert. Es wurden keine Bestellungen übernommen.")
			}
			if seen[raw.ID] {
				return nil, errors.New("Die Seitenfolge des Shops hat sich während des Abrufs geändert. Bitte erneut abrufen.")
			}
			seen[raw.ID] = true
			orders = append(orders, normalizeCustom(raw))
		}
		if batch.NextCursor == nil || *batch.NextCursor == "" {
			return orders, nil
		}
		if *batch.NextCursor == cursor || len(*batch.NextCursor) > 1024 || len(batch.Orders) == 0 {
			return nil, errors.New("Die Seitenfolge des Shops ist unvollständig. Es wurden keine Bestellungen übernommen.")
		}
		cursor = *batch.NextCursor
	}
	return nil, errors.New("Der Import überschreitet 100.000 Bestellungen. Bitte einen späteren Importbeginn wählen.")
}

// clip removes control characters and limits the length of a shop text.
func clip(s string, max int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == ' ' }), " ")
	if runes := []rune(s); len(runes) > max {
		return strings.TrimSpace(string(runes[:max]))
	}
	return s
}

// clipText is clip for texts that may have several lines.
func clipText(s string, max int) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = clip(l, max)
	}
	s = strings.TrimSpace(strings.Join(lines, "\n"))
	if runes := []rune(s); len(runes) > max {
		return strings.TrimSpace(string(runes[:max]))
	}
	return s
}

func normalizeCustom(raw customOrder) Order {
	a := raw.Customer.Address
	o := Order{
		ExternalID:         raw.ID,
		Number:             clip(raw.Number, 64),
		CustomerExternalID: clip(raw.Customer.ID, 100),
		Currency:           strings.ToUpper(strings.TrimSpace(raw.Currency)),
		Gross:              strings.TrimSpace(raw.Totals.Gross),
		CreatedAt:          wooDate(raw.CreatedAt),
		UpdatedAt:          wooDate(raw.UpdatedAt),
		Paid:               raw.PaidAt != nil && *raw.PaidAt != "",
		AwaitingRelease:    !raw.ReadyForInvoice,
	}
	if o.Paid {
		o.PaidAt = wooDate(*raw.PaidAt)
	}
	// Only a plain calendar day counts as delivered.
	if _, err := time.Parse(time.DateOnly, raw.FulfilledOn); err == nil {
		o.FulfilledOn = raw.FulfilledOn
	}
	o.Customer = customer(clip(raw.Customer.FirstName, 100), clip(raw.Customer.LastName, 100), clip(raw.Customer.Company, 200), clip(raw.Customer.Email, 254),
		clip(a.Street, 100), clip(a.Additional, 100), clip(a.Postcode, 20), clip(a.City, 100), clip(a.Country, 2))
	// Paid, shipped and completed look the same to an invoice. Keeping them
	// apart would flag every shipped order as changed after its invoice.
	switch raw.Status {
	case "pending":
		o.Status = "pending"
	case "paid", "shipped", "completed":
		o.Status = "paid"
	case "canceled":
		o.Status = "canceled"
		review(&o, "Die Bestellung ist im Shop storniert.")
	case "refunded":
		o.Status = "refunded"
		review(&o, "Erstattungen benötigen eine manuelle Prüfung und gegebenenfalls eine Rechnungskorrektur.")
	default:
		o.Status = clip(raw.Status, 40)
		review(&o, "Der Bestellstatus des Shops ist unbekannt und benötigt eine manuelle Prüfung.")
	}
	for _, d := range raw.Documents {
		if CustomDocumentNumber.MatchString(d.Number) && !slices.Contains(o.ShopDocuments, d.Number) {
			o.ShopDocuments = append(o.ShopDocuments, d.Number)
			if customSum.MatchString(d.SHA256) {
				if o.ShopDocumentSums == nil {
					o.ShopDocumentSums = map[string]string{}
				}
				o.ShopDocumentSums[d.Number] = strings.ToLower(d.SHA256)
			}
			if sent := customSentAt(d.SentAt); sent != "" {
				if o.ShopDeliveries == nil {
					o.ShopDeliveries = map[string]string{}
				}
				o.ShopDeliveries[d.Number] = sent
			}
		}
	}

	lines := []normalizedLine{}
	for i, l := range raw.Lines {
		id := clip(l.ID, 100)
		if id == "" {
			id = fmt.Sprintf("line-%d", i+1)
		}
		switch l.Kind {
		case "item", "shipping", "fee":
		default:
			review(&o, "Eine Position hat eine unbekannte Art und benötigt eine Prüfung.")
		}
		lines = append(lines, normalizedLine{id: l.Kind + "-" + id, name: clip(l.Name, 200), description: clipText(l.Description, 1000), article: clip(l.SKU, 100), quantity: strings.TrimSpace(l.Quantity),
			net: strings.TrimSpace(l.NetTotal), tax: strings.TrimSpace(l.TaxTotal), rate: strings.TrimSpace(l.TaxRate), knownRate: strings.TrimSpace(l.TaxRate) != ""})
	}
	for i, adj := range raw.Adjustments {
		rate := strings.TrimSpace(adj.TaxRate)
		category := "S"
		if r, err := boundedDecimal(rate); err == nil && r.IsZero() {
			category = "Z"
		}
		reason := clip(adj.Name, 200)
		if reason == "" {
			reason = "Shop-Rabatt"
		}
		if adj.Kind != "discount" && adj.Kind != "surcharge" {
			review(&o, "Ein Rabatt oder Zuschlag hat eine unbekannte Art und benötigt eine Prüfung.")
		}
		o.Adjustments = append(o.Adjustments, model.InvoiceAdjustment{ID: fmt.Sprintf("shop-adjustment-%d", i+1), Charge: adj.Kind == "surcharge",
			Amount: strings.TrimSpace(adj.NetAmount), Reason: reason, TaxCategory: category, TaxRate: rate})
	}
	finishOrder(&o, lines, strings.TrimSpace(raw.Totals.Tax))
	return o
}

// UploadError reports a rejected document upload. Permanent errors repeat
// unchanged until someone acts; the others may succeed on a later attempt.
type UploadError struct {
	Status    int
	Permanent bool
	// RetryAfter is how long the shop asks to wait.
	RetryAfter time.Duration
	message    string
}

func (e *UploadError) Error() string { return e.message }

// retryAfter reads the header of the same name: seconds or a date.
func retryAfter(header string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseUint(strings.TrimSpace(header), 10, 31); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil {
		return max(0, at.Sub(now))
	}
	return 0
}

func uploadError(status int, permanent bool, message string) error {
	return &UploadError{Status: status, Permanent: permanent, message: message}
}

// UploadDocument sends an issued document to a shop of the papierleicht shop
// interface. Repeating it with the same content is safe. The receipt tells
// what the shop does with the document next.
func (c *Client) UploadDocument(ctx context.Context, conn Connection, credentials Credentials, orderExternalID string, doc Document) (receipt DocumentReceipt, _ error) {
	conn, err := NormalizeConnection(conn)
	if err != nil {
		return receipt, uploadError(0, true, err.Error())
	}
	if conn.Provider != CustomProvider {
		return receipt, uploadError(0, true, "Diese Shop-Anbindung nimmt keine Rechnungen an.")
	}
	if err = ValidateCredentials(conn.Provider, credentials); err != nil {
		return receipt, uploadError(0, true, err.Error())
	}
	if !customOrderID.MatchString(orderExternalID) {
		return receipt, uploadError(0, true, "Die Bestellkennung ist für die Shop-Schnittstelle ungültig.")
	}
	if !CustomDocumentNumber.MatchString(doc.Number) || strings.Trim(doc.Number, ".") == "" {
		return receipt, uploadError(0, true, "Die Rechnungsnummer enthält Zeichen, die die Shop-Schnittstelle nicht erlaubt (erlaubt: A–Z, a–z, 0–9, Punkt, Unterstrich, Bindestrich).")
	}
	if len(doc.PDF) == 0 {
		return receipt, uploadError(0, true, "Zur Rechnung gibt es kein PDF.")
	}
	body := map[string]any{"type": doc.Type, "issued_on": doc.IssuedOn, "currency": doc.Currency, "gross_total": doc.GrossTotal, "corrects": nil,
		"pdf": base64.StdEncoding.EncodeToString(doc.PDF), "xml": nil}
	if doc.Corrects != "" {
		body["corrects"] = doc.Corrects
	}
	if len(doc.XML) > 0 {
		body["xml"] = base64.StdEncoding.EncodeToString(doc.XML)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return receipt, uploadError(0, true, "Die Rechnung ließ sich nicht für den Shop vorbereiten.")
	}
	endpoint := conn.URL + "/v1/orders/" + orderExternalID + "/documents/" + doc.Number
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(raw))
	if err != nil {
		return receipt, uploadError(0, true, "Die Shop-Anfrage konnte nicht erstellt werden.")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+credentials.APIKey)
	// The deadline of the context applies: a document needs longer than a list.
	client := *c.http
	client.Timeout = 0
	res, err := client.Do(req)
	if err != nil {
		return receipt, uploadError(0, false, "Der Shop ist nicht erreichbar. Die Rechnung wird später erneut gesendet.")
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	switch {
	case res.StatusCode == http.StatusOK || res.StatusCode == http.StatusCreated:
		var answer struct {
			Number   string `json:"number"`
			SHA256   string `json:"sha256"`
			Delivery string `json:"delivery"`
			SentAt   string `json:"sent_at"`
		}
		sum := sha256.Sum256(doc.PDF)
		if json.Unmarshal(data, &answer) != nil || answer.Number != doc.Number || !strings.EqualFold(answer.SHA256, hex.EncodeToString(sum[:])) {
			return receipt, uploadError(res.StatusCode, false, "Der Shop hat den Empfang der Rechnung nicht eindeutig bestätigt.")
		}
		if answer.Delivery == DeliveryShop || answer.Delivery == DeliveryManual {
			receipt.Delivery = answer.Delivery
		}
		receipt.SentAt = customSentAt(answer.SentAt)
		return receipt, nil
	case res.StatusCode == http.StatusConflict:
		return receipt, uploadError(res.StatusCode, true, "Im Shop liegt unter dieser Rechnungsnummer schon ein anderes Dokument. Prüf die Rechnung im Shop.")
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return receipt, uploadError(res.StatusCode, true, "Der Shop lehnt den Schlüssel ab oder erlaubt ihm keine Uploads. Prüf den Schlüssel und sein Recht „Rechnungen hochladen“.")
	case res.StatusCode == http.StatusNotFound:
		return receipt, uploadError(res.StatusCode, true, "Der Shop kennt die Bestellung nicht (mehr).")
	case res.StatusCode == http.StatusRequestEntityTooLarge:
		return receipt, uploadError(res.StatusCode, true, "Die Rechnung ist dem Shop zu groß.")
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return receipt, &UploadError{Status: res.StatusCode, RetryAfter: retryAfter(res.Header.Get("Retry-After"), time.Now()), message: fmt.Sprintf("Der Shop ist gerade nicht bereit (HTTP %d). Die Rechnung wird später erneut gesendet.", res.StatusCode)}
	default:
		return receipt, uploadError(res.StatusCode, true, fmt.Sprintf("Der Shop hat die Rechnung abgelehnt (HTTP %d).", res.StatusCode))
	}
}
