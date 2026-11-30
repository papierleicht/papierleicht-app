package service

import (
	"errors"
	"fmt"
	"strings"

	"papierleicht.de/core/extension"
	"papierleicht.de/core/gdpdu"
	"papierleicht.de/core/model"
)

// Modules (see package extension) come in through NewInvoiceService. Here
// they add hints before an invoice is issued, warnings before a record is
// cancelled or deleted, tables to the tax audit and sections to the
// Verfahrensdokumentation.

// UsedBy names how modules still refer to a receipt ("expense"), a received
// document ("received") or a customer ("customer"). The window shows the
// texts in its confirmation before cancelling or deleting; they never block.
func (s *InvoiceService) UsedBy(kind, id string) ([]string, error) {
	switch kind {
	case extension.RefExpense, extension.RefReceived, extension.RefCustomer:
	default:
		return nil, errors.New("Unbekannte Art von Datensatz.")
	}
	out := s.store.UsedBy(extension.Reference{Kind: kind, ID: id})
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// extensionHints asks the modules about a draft. Hints never block.
func (s *InvoiceService) extensionHints(d model.InvoiceDraft) []model.ValidationIssue {
	var out []model.ValidationIssue
	for _, e := range s.store.Extensions() {
		if e.Hooks.InvoiceHints == nil {
			continue
		}
		for _, hint := range e.Hooks.InvoiceHints(s.store.DB(), d) {
			if hint = strings.TrimSpace(hint); hint != "" {
				out = append(out, model.ValidationIssue{Stage: "advice", RuleID: "EXT-" + strings.ToUpper(e.ID), Severity: "information", Message: hint})
			}
		}
	}
	return out
}

// extensionTables are the modules' tables for the tax audit. Without rows
// they only describe the tables, as the Verfahrensdokumentation does.
func (s *InvoiceService) extensionTables(from, to string, rows bool) ([]gdpdu.Table, error) {
	used := map[string]bool{}
	for _, t := range (auditRecords{}).tables(fileNames{}) {
		used[strings.ToLower(t.Name)], used[strings.ToLower(t.File)] = true, true
	}
	var out []gdpdu.Table
	for _, e := range s.store.Extensions() {
		for _, a := range e.AuditTables {
			t := gdpdu.Table{File: extension.TableName(e.ID, a.Table) + ".csv", Name: a.Name, Description: a.Description, Keys: a.Keys}
			if used[strings.ToLower(t.Name)] || used[strings.ToLower(t.File)] {
				return nil, fmt.Errorf("Das Modul „%s“ nennt eine Tabelle %s, die es schon gibt.", e.ID, a.Name)
			}
			used[strings.ToLower(t.Name)], used[strings.ToLower(t.File)] = true, true
			sources := make([]string, len(a.Columns))
			for i, c := range a.Columns {
				t.Columns = append(t.Columns, c.Column)
				sources[i] = c.Source
			}
			if a.DateColumn != "" || a.Rows != nil {
				t.From, t.To = from, to
			}
			if rows {
				var values [][]string
				var err error
				if a.Rows != nil {
					values, err = computedRows(s.store.DB(), e.ID, a, from, to)
				} else {
					values, err = s.store.ExtensionRows(e.ID, a.Table, sources, a.DateColumn, from, to)
				}
				if err != nil {
					return nil, err
				}
				for _, row := range values {
					for i, c := range t.Columns {
						switch c.Kind {
						case gdpdu.Date:
							row[i] = gdpdu.Day(row[i])
						case gdpdu.Number:
							row[i] = gdpdu.Amount(row[i])
						}
					}
					t.Rows = append(t.Rows, row)
				}
			}
			out = append(out, t)
		}
	}
	return out, nil
}

// computedRows asks a module for the rows of a computed table and checks
// that each row has a text per column.
func computedRows(q extension.Querier, id string, a extension.AuditTable, from, to string) ([][]string, error) {
	values, err := a.Rows(q, from, to)
	if err != nil {
		return nil, fmt.Errorf("Das Modul „%s“ konnte die Tabelle %s nicht berechnen: %w", id, a.Name, err)
	}
	out := make([][]string, 0, len(values))
	for _, row := range values {
		if len(row) != len(a.Columns) {
			return nil, fmt.Errorf("Das Modul „%s“ liefert für die Tabelle %s Zeilen mit %d statt %d Spalten.", id, a.Name, len(row), len(a.Columns))
		}
		out = append(out, append([]string(nil), row...))
	}
	return out, nil
}

// procedureSection is a section a module adds to the Verfahrensdokumentation.
type procedureSection struct {
	Title      string
	Paragraphs []string
}

func (s *InvoiceService) extensionSections() []procedureSection {
	var out []procedureSection
	for _, e := range s.store.Extensions() {
		for _, section := range e.Procedure {
			p := procedureSection{Title: section.Title}
			for _, text := range strings.Split(strings.ReplaceAll(section.Text, "\r\n", "\n"), "\n\n") {
				if text = strings.TrimSpace(text); text != "" {
					p.Paragraphs = append(p.Paragraphs, text)
				}
			}
			if p.Title != "" || len(p.Paragraphs) > 0 {
				out = append(out, p)
			}
		}
	}
	return out
}
