package shops

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func testCustomConn() Connection {
	return Connection{Provider: CustomProvider, URL: "https://shop.example/api/papierleicht/"}
}

func testCustomCredentials() Credentials { return Credentials{APIKey: "key_test"} }

// A paid order of a shop under § 19 UStG, as the interface describes it.
const customOrderJSON = `{
  "id": "d660f1eb-6d52-4142-ae4e-935c10cf195d", "number": "GZ-1002",
  "created_at": "2026-11-23T22:37:25Z", "updated_at": "2026-11-23T22:37:55Z",
  "status": "shipped", "paid_at": "2026-11-23T22:37:55Z", "ready_for_invoice": true, "fulfilled_on": "2026-11-24", "currency": "EUR",
  "customer": { "id": "u1", "email": "kim@example.org", "first_name": "Kim", "last_name": "Muster", "company": null,
    "address": { "street": "Weg 1", "additional": null, "postcode": "10115", "city": "Berlin", "country": "DE" } },
  "lines": [
    { "id": "a1", "kind": "item", "name": "Notizbuch\u0007 „Alltag“", "description": "A5", "sku": null, "quantity": "2", "net_total": "24.00", "tax_rate": "0", "tax_total": "0.00" },
    { "id": "shipping", "kind": "shipping", "name": "Versand: DHL", "quantity": "1", "net_total": "4.90", "tax_rate": "0", "tax_total": "0.00" }
  ],
  "adjustments": [ { "kind": "discount", "name": "Gutschein HERBST", "net_amount": "2.40", "tax_rate": "0" } ],
  "totals": { "gross": "26.50", "tax": "0.00" },
  "documents": [ { "type": "invoice", "number": "RE-2026-0042", "issued_on": "2026-11-24", "sha256": "x", "sent_at": "2026-11-24T10:05:00+01:00" }, { "number": "RE-2026-0043", "sent_at": null }, { "number": "RE-2026-0044", "sent_at": "gestern" }, { "number": "../bad" } ]
}`

func TestCustomManifestAndOrders(t *testing.T) {
	var paths []string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer key_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		switch {
		case r.URL.Path == "/api/papierleicht":
			fmt.Fprint(w, `{"api":"papierleicht-shop","versions":["1"],"capabilities":["documents.write","orders.read","other"]}`)
		case r.URL.Query().Get("cursor") == "":
			fmt.Fprintf(w, `{"orders":[%s],"next_cursor":"c2"}`, customOrderJSON)
		default:
			fmt.Fprint(w, `{"orders":[{"id":"o2","number":"GZ-1003","created_at":"2026-11-24T08:00:00Z","updated_at":"2026-11-24T08:00:00Z","status":"pending","paid_at":null,"ready_for_invoice":false,"currency":"EUR",
			  "customer":{"first_name":"A","last_name":"B","email":"a@b.example","address":{"street":"S 1","postcode":"1","city":"C","country":"de"}},
			  "lines":[{"id":"x","kind":"item","name":"Karte","quantity":"1","net_total":"3.00","tax_rate":"0","tax_total":"0.00"}],"adjustments":[],"totals":{"gross":"3.00","tax":"0.00"}}],"next_cursor":null}`)
		}
	})
	manifest, err := c.CustomManifest(context.Background(), testCustomConn(), testCustomCredentials())
	if err != nil || strings.Join(manifest.Capabilities, ",") != "documents.write,orders.read" {
		t.Fatalf("manifest: %+v %v", manifest, err)
	}
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	orders, err := c.FetchOrders(context.Background(), testCustomConn(), testCustomCredentials(), since)
	if err != nil || len(orders) != 2 {
		t.Fatalf("orders: %+v %v", orders, err)
	}
	if !strings.Contains(paths[1], "updated_since=2026-11-01T00%3A00%3A00Z") || !strings.Contains(paths[2], "cursor=c2") {
		t.Fatalf("requests: %v", paths)
	}
	o := orders[0]
	if o.ReviewReason != "" || o.AwaitingRelease || !o.Paid || o.Status != "paid" || o.Gross != "26.50" || o.Customer.Name != "Kim Muster" || o.Customer.Address.Country != "DE" {
		t.Fatalf("order: %+v", o)
	}
	if o.FulfilledOn != "2026-11-24" {
		t.Fatalf("fulfilled on: %q", o.FulfilledOn)
	}
	for _, bad := range []string{`null`, `""`, `"2026-11-24T10:00:00Z"`, `"24.11.2026"`} {
		var raw customOrder
		if err := json.Unmarshal([]byte(strings.Replace(customOrderJSON, `"2026-11-24", "currency"`, bad+`, "currency"`, 1)), &raw); err != nil {
			t.Fatal(err)
		}
		if got := normalizeCustom(raw).FulfilledOn; got != "" {
			t.Fatalf("fulfilled_on %s accepted as %q", bad, got)
		}
	}
	if len(o.Lines) != 2 || o.Lines[0].Name != "Notizbuch „Alltag“" || o.Lines[0].TaxCategory != "Z" || o.Lines[0].UnitPrice != "12" || o.Lines[0].ID != "item-a1" {
		t.Fatalf("lines: %+v", o.Lines)
	}
	if len(o.Adjustments) != 1 || o.Adjustments[0].Charge || o.Adjustments[0].Amount != "2.40" || o.Adjustments[0].TaxCategory != "Z" || o.Adjustments[0].Reason != "Gutschein HERBST" {
		t.Fatalf("adjustments: %+v", o.Adjustments)
	}
	if strings.Join(o.ShopDocuments, ",") != "RE-2026-0042,RE-2026-0043,RE-2026-0044" {
		t.Fatalf("documents: %v", o.ShopDocuments)
	}
	// Only a real time counts as sent to the customer.
	if len(o.ShopDeliveries) != 1 || o.ShopDeliveries["RE-2026-0042"] != "2026-11-24T09:05:00Z" {
		t.Fatalf("deliveries: %v", o.ShopDeliveries)
	}
	if !orders[1].AwaitingRelease || orders[1].Paid || orders[1].Status != "pending" || orders[1].Customer.Address.Country != "DE" {
		t.Fatalf("unreleased order: %+v", orders[1])
	}
}

func TestCustomRejectsOtherAPIsAndReadlessKeys(t *testing.T) {
	for name, body := range map[string]string{
		"other api":     `{"api":"something","versions":["1"],"capabilities":["orders.read"]}`,
		"other version": `{"api":"papierleicht-shop","versions":["2"],"capabilities":["orders.read"]}`,
		"no read right": `{"api":"papierleicht-shop","versions":["1"],"capabilities":["documents.write"]}`,
	} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
		if _, err := c.CustomManifest(context.Background(), testCustomConn(), testCustomCredentials()); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if err := ValidateCredentials(CustomProvider, Credentials{APIKey: "with space"}); err == nil {
		t.Fatal("key with space accepted")
	}
}

func TestCustomRejectsUnsafeIDsAndLoopingCursors(t *testing.T) {
	for name, body := range map[string]string{
		"unsafe id":      `{"orders":[{"id":"../x"}],"next_cursor":null}`,
		"looping cursor": `{"orders":[{"id":"a"}],"next_cursor":""}`,
	} {
		calls := 0
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			if name == "looping cursor" {
				fmt.Fprintf(w, `{"orders":[{"id":"a%d"}],"next_cursor":"same"}`, calls)
				return
			}
			fmt.Fprint(w, body)
		})
		if _, err := c.FetchOrders(context.Background(), testCustomConn(), testCustomCredentials(), time.Now()); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestCustomUploadDocument(t *testing.T) {
	pdf := []byte("%PDF-1.7 test")
	sum := sha256.Sum256(pdf)
	doc := Document{Type: "invoice", Number: "RE-2026-0042", IssuedOn: "2026-11-24", Currency: "EUR", GrossTotal: "26.50", PDF: pdf, XML: []byte("<x/>")}
	status := http.StatusCreated
	var got map[string]any
	var path, method string
	extra := ""
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		path, method = r.URL.Path, r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		w.WriteHeader(status)
		if status < 300 {
			fmt.Fprintf(w, `{"type":"invoice","number":"RE-2026-0042","sha256":"%s","created":true%s}`, hex.EncodeToString(sum[:]), extra)
		}
	})
	// A shop that says nothing about delivery leaves the receipt empty.
	receipt, err := c.UploadDocument(context.Background(), testCustomConn(), testCustomCredentials(), "d660f1eb", doc)
	if err != nil || receipt != (DocumentReceipt{}) {
		t.Fatalf("receipt: %+v %v", receipt, err)
	}
	if method != http.MethodPut || path != "/api/papierleicht/v1/orders/d660f1eb/documents/RE-2026-0042" ||
		got["pdf"] != base64.StdEncoding.EncodeToString(pdf) || got["xml"] != base64.StdEncoding.EncodeToString([]byte("<x/>")) || got["gross_total"] != "26.50" || got["corrects"] != nil {
		t.Fatalf("request: %s %s %+v", method, path, got)
	}
	extra = `,"delivery":"shop","sent_at":null`
	if receipt, err = c.UploadDocument(context.Background(), testCustomConn(), testCustomCredentials(), "d660f1eb", doc); err != nil || receipt != (DocumentReceipt{Delivery: DeliveryShop}) {
		t.Fatalf("shop delivers: %+v %v", receipt, err)
	}
	extra = `,"delivery":"something","sent_at":"2026-11-24T09:05:00Z"`
	if receipt, err = c.UploadDocument(context.Background(), testCustomConn(), testCustomCredentials(), "d660f1eb", doc); err != nil || receipt != (DocumentReceipt{SentAt: "2026-11-24T09:05:00Z"}) {
		t.Fatalf("already sent: %+v %v", receipt, err)
	}
	for code, permanent := range map[int]bool{http.StatusConflict: true, http.StatusForbidden: true, http.StatusNotFound: true, http.StatusTooManyRequests: false, http.StatusServiceUnavailable: false} {
		status = code
		_, err := c.UploadDocument(context.Background(), testCustomConn(), testCustomCredentials(), "d660f1eb", doc)
		var upload *UploadError
		if !errors.As(err, &upload) || upload.Permanent != permanent || upload.Status != code {
			t.Fatalf("HTTP %d: %v", code, err)
		}
	}
	doc.Number = "RE/2026/1"
	var upload *UploadError
	if _, err := c.UploadDocument(context.Background(), testCustomConn(), testCustomCredentials(), "d660f1eb", doc); !errors.As(err, &upload) || !upload.Permanent {
		t.Fatalf("number with slash: %v", err)
	}
}

func TestCustomKeepsLinesSKUAndSums(t *testing.T) {
	sum := strings.Repeat("Ab", 32)
	o := normalizeCustom(customOrder{ID: "o1", Documents: []customDocument{{Number: "RE-1", SHA256: sum}, {Number: "RE-2", SHA256: "kurz"}},
		Lines: []customLine{{ID: "a", Kind: "item", Name: "N", Description: " A5 \r\nliniert\tblau\n", SKU: "SKU 1\n", Quantity: "1", NetTotal: "1.00", TaxRate: "0", TaxTotal: "0.00"}}})
	if o.Lines[0].Description != "A5\nliniert blau" || o.Lines[0].ArticleNumber != "SKU 1" {
		t.Fatalf("%+v", o.Lines[0])
	}
	if len(o.ShopDocuments) != 2 || len(o.ShopDocumentSums) != 1 || o.ShopDocumentSums["RE-1"] != strings.ToLower(sum) {
		t.Fatalf("%v %v", o.ShopDocuments, o.ShopDocumentSums)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for header, want := range map[string]time.Duration{"": 0, "90": 90 * time.Second, "x": 0, "-5": 0, "Mon, 30 Nov 2026 13:00:00 GMT": time.Hour, "Mon, 30 Nov 2026 11:00:00 GMT": 0} {
		if got := retryAfter(header, now); got != want {
			t.Errorf("%q: %s", header, got)
		}
	}
}
