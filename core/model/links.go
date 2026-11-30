package model

import (
	"encoding/json"
	"errors"
	"strings"
)

// Link points from an invoice, or one of its lines, to another record. Links
// are internal: neither the PDF nor the XML shows them.
//
// Kind names the kind of record: LinkReceived and LinkExpense are the core's,
// a module's kinds read "ext:<module>:<object>" like its objects in the change
// log. A program keeps links of kinds it does not know as they are and shows
// their Label.
type Link struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	// Label keeps how the record read when it was linked.
	Label string `json:"label,omitempty"`
}

// Kinds of the core's links.
const (
	// LinkReceived is a received document (ReceivedInvoice).
	LinkReceived = "received"
	// LinkExpense is a receipt captured by hand.
	LinkExpense = "expense"
	// LinkModulePrefix starts the kinds of modules.
	LinkModulePrefix = "ext:"
)

// Module reports whether a module made the link.
func (l Link) Module() bool { return strings.HasPrefix(l.Kind, LinkModulePrefix) }

// Is reports whether the link points to the record of kind and id.
func (l Link) Is(kind, id string) bool { return l.Kind == kind && l.ID == id }

// Key is "<kind>:<id>", one text for the record. Kinds never end in the ID,
// so ParseLinkKey reads a key back.
func (l Link) Key() string { return l.Kind + ":" + l.ID }

// ParseLinkKey reads a key of Link.Key: the core's kinds have one part, a
// module's kind three ("ext:<module>:<object>"); the rest is the ID. Module
// IDs and objects contain no colon.
func ParseLinkKey(key string) (Link, bool) {
	parts := 1
	if strings.HasPrefix(key, LinkModulePrefix) {
		parts = 3
	}
	fields := strings.SplitN(key, ":", parts+1)
	if len(fields) != parts+1 || fields[parts] == "" {
		return Link{}, false
	}
	for _, f := range fields[:parts] {
		if f == "" {
			return Link{}, false
		}
	}
	return Link{Kind: strings.Join(fields[:parts], ":"), ID: fields[parts]}, true
}

// UnmarshalJSON reads a line, also as invoices saved before purchase sources
// were links stored it: the text "received:<id>" or "expense:<id>" in
// purchaseSource with its label in purchaseSourceLabel. Such invoices stay as
// they were stored; saving a draft writes the link.
func (l *InvoiceLine) UnmarshalJSON(data []byte) error {
	type plain InvoiceLine
	var v struct {
		plain
		LegacySource      string `json:"purchaseSource"`
		LegacySourceLabel string `json:"purchaseSourceLabel"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*l = InvoiceLine(v.plain)
	if l.PurchaseSource == nil && v.LegacySource != "" {
		if link, ok := ParseLinkKey(v.LegacySource); ok {
			link.Label = v.LegacySourceLabel
			l.PurchaseSource = &link
		}
	}
	return nil
}

// CheckLinks refuses a link of the invoice or its lines that names no record.
func CheckLinks(d InvoiceDraft) error {
	valid := func(links []Link) bool {
		for _, l := range links {
			if strings.TrimSpace(l.Kind) == "" || strings.TrimSpace(l.ID) == "" {
				return false
			}
		}
		return true
	}
	ok := valid(d.Links)
	for _, l := range d.Lines {
		ok = ok && valid(l.Links)
		if l.PurchaseSource != nil {
			ok = ok && valid([]Link{*l.PurchaseSource})
		}
	}
	if !ok {
		return errors.New("Eine Verknüpfung braucht eine Art und eine Kennung.")
	}
	return nil
}

// LinksTo reports whether the invoice or one of its lines points to the
// record, the purchase sources included.
func (d InvoiceDraft) LinksTo(kind, id string) bool {
	return len(d.LinkedLines(kind, id)) > 0 || linksTo(d.Links, kind, id)
}

// LinkedLines lists the IDs of the lines that point to the record, by their
// links or their purchase source.
func (d InvoiceDraft) LinkedLines(kind, id string) []string {
	var out []string
	for _, l := range d.Lines {
		if linksTo(l.Links, kind, id) || (l.PurchaseSource != nil && l.PurchaseSource.Is(kind, id)) {
			out = append(out, l.ID)
		}
	}
	return out
}

func linksTo(links []Link, kind, id string) bool {
	for _, l := range links {
		if l.Is(kind, id) {
			return true
		}
	}
	return false
}

// WithoutModuleLinks is the draft for a copy: the links of modules stay with
// the invoice they were made for. The core's own links and every other value
// are copied; the source keeps its slices.
func WithoutModuleLinks(d InvoiceDraft) InvoiceDraft {
	d.Links = coreLinks(d.Links)
	lines := make([]InvoiceLine, len(d.Lines))
	for i, l := range d.Lines {
		l.Links = coreLinks(l.Links)
		if l.PurchaseSource != nil {
			if l.PurchaseSource.Module() {
				l.PurchaseSource = nil
			} else {
				source := *l.PurchaseSource
				l.PurchaseSource = &source
			}
		}
		l.Attributes = append([]LineAttribute(nil), l.Attributes...)
		lines[i] = l
	}
	if d.Lines != nil {
		d.Lines = lines
	}
	return d
}

func coreLinks(links []Link) []Link {
	var out []Link
	for _, l := range links {
		if !l.Module() {
			out = append(out, l)
		}
	}
	return out
}

// LinkingInvoice is an invoice, draft or issued, that points to a record.
type LinkingInvoice struct {
	ID           string `json:"id"`
	Number       string `json:"number"`
	Kind         string `json:"kind"`
	Status       string `json:"status"`
	IssueDate    string `json:"issueDate"`
	CustomerName string `json:"customerName"`
	// Invoice is true when the invoice itself points to the record.
	Invoice bool `json:"invoice"`
	// Lines are the IDs of its lines that point to it.
	Lines []string `json:"lines,omitempty"`
}
