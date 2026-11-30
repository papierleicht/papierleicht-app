// Package shops normalizes shop orders for local invoicing. Shops of the
// papierleicht shop interface (custom.go) also receive the issued invoices.
package shops

import (
	"context"
	"time"

	"papierleicht.de/core/model"
)

type Connection struct {
	ID               string `json:"id"`
	Provider         string `json:"provider"`
	Label            string `json:"label"`
	URL              string `json:"url"`
	SiteID           string `json:"siteId,omitempty"`
	Enabled          bool   `json:"enabled"`
	AutoCreateDrafts bool   `json:"autoCreateDrafts"`
	ImportFrom       string `json:"importFrom"`
	LastSync         string `json:"lastSync"`
	LastError        string `json:"lastError"`
	HasCredentials   bool   `json:"hasCredentials"`
	// Capabilities are what a shop of the papierleicht shop interface allows
	// its key ("orders.read", "documents.write"); empty for other providers.
	Capabilities []string `json:"capabilities,omitempty"`
}

// Credentials are stored only in the OS keychain, never in connection metadata.
type Credentials struct {
	APIKey         string `json:"apiKey,omitempty"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	AccessToken    string `json:"accessToken"`
	ClientID       string `json:"clientId"`
	ClientSecret   string `json:"clientSecret"`
	ConsumerKey    string `json:"consumerKey"`
	ConsumerSecret string `json:"consumerSecret"`
}

type Order struct {
	ID                 string         `json:"id"`
	ConnectionID       string         `json:"connectionId"`
	ExternalID         string         `json:"externalId"`
	Number             string         `json:"number"`
	CustomerExternalID string         `json:"customerExternalId"`
	Customer           model.Customer `json:"customer"`
	Currency           string         `json:"currency"`
	Gross              string         `json:"gross"`
	CreatedAt          string         `json:"createdAt"`
	UpdatedAt          string         `json:"updatedAt"`
	Status             string         `json:"status"`
	Paid               bool           `json:"paid"`
	// PaidAt is when the shop received the payment, if it reports that.
	PaidAt      string                    `json:"paidAt,omitempty"`
	Lines       []model.InvoiceLine       `json:"lines"`
	Adjustments []model.InvoiceAdjustment `json:"adjustments"`
	// SourceTaxes hold the shop's VAT per rate where its line rounding differs.
	SourceTaxes     []model.SourceTax `json:"sourceTaxes,omitempty"`
	ReviewReason    string            `json:"reviewReason"`
	ConversionError string            `json:"conversionError,omitempty"`
	InvoiceID       string            `json:"invoiceId"`
	ImportedAt      string            `json:"importedAt"`
	// FulfilledOn is the day (YYYY-MM-DD) the shop delivered the whole order, if
	// it reports that. It becomes the delivery date of the invoice.
	FulfilledOn string `json:"fulfilledOn,omitempty"`
	// AwaitingRelease means the shop has not released the order for
	// invoicing yet (ready_for_invoice false), e.g. while it waits for payment.
	AwaitingRelease bool `json:"awaitingRelease,omitempty"`
	// ShopDocuments are the numbers of documents the shop already holds.
	ShopDocuments []string `json:"shopDocuments,omitempty"`
	// ShopDocumentSums are the SHA-256 sums the shop names for them.
	ShopDocumentSums map[string]string `json:"shopDocumentSums,omitempty"`
	// ShopDeliveries tell when the shop sent a document on to its customer, by
	// document number. Empty for shops that do not report it.
	ShopDeliveries map[string]string `json:"shopDeliveries,omitempty"`
	// Upload is the state of sending the issued invoice back to the shop.
	// Only the app writes it; a poll never replaces it.
	Upload *DocumentUpload `json:"upload,omitempty"`
}

// DocumentUpload follows one issued invoice on its way back to a shop.
type DocumentUpload struct {
	Number   string `json:"number"`
	SentAt   string `json:"sentAt,omitempty"`
	Error    string `json:"error,omitempty"`
	Attempts int    `json:"attempts,omitempty"`
	// RetryAfter is the earliest time of the next automatic attempt.
	RetryAfter string `json:"retryAfter,omitempty"`
	// Delivery is what the shop does with the document: "shop" sends it to the
	// customer itself, "manual" only keeps it. Empty if the shop does not say.
	Delivery string `json:"delivery,omitempty"`
	// DeliveredAt is when the shop sent the invoice on to its customer, as the
	// shop reports it. SentAt only means that the shop holds the document.
	DeliveredAt string `json:"deliveredAt,omitempty"`
}

// Values of DocumentUpload.Delivery.
const (
	DeliveryShop   = "shop"
	DeliveryManual = "manual"
)

// DocumentReceipt is what a shop answers to an uploaded document.
type DocumentReceipt struct {
	// Delivery is DeliveryShop, DeliveryManual or empty.
	Delivery string
	// SentAt is when the customer received the document from the shop; empty
	// while that has not happened.
	SentAt string
}

// Document is an issued invoice or credit note for the shop.
type Document struct {
	Type       string // "invoice" or "credit_note"
	Number     string
	IssuedOn   string
	Currency   string
	GrossTotal string
	Corrects   string
	PDF        []byte
	XML        []byte
}

// Manifest describes a shop of the papierleicht shop interface.
type Manifest struct {
	API          string   `json:"api"`
	Versions     []string `json:"versions"`
	Capabilities []string `json:"capabilities"`
	Shop         struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"shop"`
	Limits struct {
		DocumentMaxBytes int64 `json:"document_max_bytes"`
	} `json:"limits"`
}

// DocumentClient is implemented by fetchers that can talk to shops of the
// papierleicht shop interface beyond reading orders.
type DocumentClient interface {
	CustomManifest(context.Context, Connection, Credentials) (Manifest, error)
	UploadDocument(context.Context, Connection, Credentials, string, Document) (DocumentReceipt, error)
}

type Overview struct {
	Connections []Connection `json:"connections"`
	Orders      []Order      `json:"orders"`
	Syncing     bool         `json:"syncing"`
}

type SyncResult struct {
	Imported int `json:"imported"`
	Drafts   int `json:"drafts"`
	Review   int `json:"review"`
}

// FetchOrders must exhaust pagination or return an error; partial results are
// never checkpointed. since is an inclusive lower bound on order modifications.
type Fetcher interface {
	FetchOrders(context.Context, Connection, Credentials, time.Time) ([]Order, error)
}
