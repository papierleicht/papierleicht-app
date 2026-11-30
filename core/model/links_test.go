package model

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestLinkKeysReadBack(t *testing.T) {
	for _, l := range []Link{{Kind: LinkReceived, ID: "abc"}, {Kind: LinkExpense, ID: "e:1"}, {Kind: "ext:projects:project", ID: "p:1"}} {
		got, ok := ParseLinkKey(l.Key())
		if !ok || got != l {
			t.Fatalf("%s read as %+v", l.Key(), got)
		}
	}
	for _, bad := range []string{"", "received", "received:", "ext:projects:project", "ext::x:1", ":1"} {
		if _, ok := ParseLinkKey(bad); ok {
			t.Fatalf("%q read as a link", bad)
		}
	}
}

func TestLineReadsTheOlderPurchaseSource(t *testing.T) {
	var l InvoiceLine
	if err := json.Unmarshal([]byte(`{"id":"a","purchasePrice":"10.00","purchaseSource":"expense:e1","purchaseSourceLabel":"Beleg B-1"}`), &l); err != nil {
		t.Fatal(err)
	}
	if l.PurchaseSource == nil || *l.PurchaseSource != (Link{Kind: LinkExpense, ID: "e1", Label: "Beleg B-1"}) || l.PurchasePrice != "10.00" || l.ID != "a" {
		t.Fatalf("line %+v", l)
	}
	raw, err := json.Marshal(l)
	if err != nil || strings.Contains(string(raw), "purchaseSource") || !strings.Contains(string(raw), `"purchaseLink":{"kind":"expense","id":"e1","label":"Beleg B-1"}`) {
		t.Fatalf("written %s %v", raw, err)
	}
	// The link wins over a text form beside it.
	if err = json.Unmarshal([]byte(`{"purchaseLink":{"kind":"received","id":"r1"},"purchaseSource":"expense:e1"}`), &l); err != nil || l.PurchaseSource.Key() != "received:r1" {
		t.Fatalf("line %+v %v", l, err)
	}
	var plain InvoiceLine
	if err = json.Unmarshal([]byte(`{"id":"b"}`), &plain); err != nil || plain.PurchaseSource != nil || plain.Links != nil || plain.Attributes != nil {
		t.Fatalf("line %+v %v", plain, err)
	}
}

func TestCopiesLeaveTheLinksOfModules(t *testing.T) {
	source := InvoiceDraft{
		Links: []Link{{Kind: "ext:projects:project", ID: "p1"}, {Kind: LinkReceived, ID: "r1"}},
		Lines: []InvoiceLine{
			{ID: "a", PurchasePrice: "5", PurchaseSource: &Link{Kind: LinkExpense, ID: "e1"}, Links: []Link{{Kind: "ext:projects:item", ID: "i1"}}, Attributes: []LineAttribute{{Name: "Farbe", Value: "Blau"}}},
			{ID: "b", PurchasePrice: "7", PurchaseSource: &Link{Kind: "ext:projects:item", ID: "i2"}},
		},
	}
	before, _ := json.Marshal(source)
	copied := WithoutModuleLinks(source)
	if !reflect.DeepEqual(copied.Links, []Link{{Kind: LinkReceived, ID: "r1"}}) || copied.Lines[0].Links != nil || copied.Lines[0].PurchaseSource.Key() != "expense:e1" {
		t.Fatalf("copy %+v", copied)
	}
	if copied.Lines[1].PurchaseSource != nil || copied.Lines[1].PurchasePrice != "7" || copied.Lines[0].Attributes[0].Value != "Blau" {
		t.Fatalf("copy %+v", copied.Lines)
	}
	copied.Lines[0].PurchaseSource.ID = "changed"
	copied.Lines[0].Attributes[0].Value = "Rot"
	if after, _ := json.Marshal(source); string(after) != string(before) {
		t.Fatal("the copy changed its source")
	}
}

func TestLinksMustNameARecord(t *testing.T) {
	ok := InvoiceDraft{Links: []Link{{Kind: "ext:a:b", ID: "1"}}, Lines: []InvoiceLine{{PurchaseSource: &Link{Kind: LinkExpense, ID: "e"}}}}
	if err := CheckLinks(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []InvoiceDraft{
		{Links: []Link{{Kind: "ext:a:b"}}},
		{Lines: []InvoiceLine{{Links: []Link{{ID: "1"}}}}},
		{Lines: []InvoiceLine{{PurchaseSource: &Link{Kind: " ", ID: "1"}}}},
	} {
		if err := CheckLinks(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
