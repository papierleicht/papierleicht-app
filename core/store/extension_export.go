package store

import (
	"fmt"
	"strings"

	"papierleicht.de/core/extension"
)

// ExtensionRows reads columns of a module table as text for the tax audit:
// files as their SHA-256, NULL as "". With dateColumn, only rows whose date
// lies between from and to.
func (s *Store) ExtensionRows(id, name string, columns []string, dateColumn, from, to string) ([][]string, error) {
	table := extension.TableName(id, name)
	if owner, _, ok := extension.SplitTable(table); !ok || owner != id {
		return nil, fmt.Errorf("invalid table %s", table)
	}
	existing, err := tableColumns(s.db, table)
	if err != nil {
		return nil, err
	}
	find := func(name string) (column, error) {
		for _, c := range existing {
			if strings.EqualFold(c.Name, name) && extension.ValidColumn(c.Name) {
				return c, nil
			}
		}
		return column{}, fmt.Errorf("table %s has no column %q", table, name)
	}
	selected := make([]column, len(columns))
	for i, name := range columns {
		if selected[i], err = find(name); err != nil {
			return nil, err
		}
	}
	where, args := "", []any{}
	if dateColumn != "" {
		date, err := find(dateColumn)
		if err != nil {
			return nil, err
		}
		where, args = "substr("+quote(date.Name)+",1,10) BETWEEN ? AND ?", []any{from, to}
	}
	ids, rows, err := readRows(s.db, table, selected, where, args...)
	if err != nil {
		return nil, err
	}
	if err = hashBlobs(s.db, table, selected, ids, rows); err != nil {
		return nil, err
	}
	out := make([][]string, len(rows))
	for r, row := range rows {
		out[r] = make([]string, len(row))
		for i, c := range row {
			if c.Kind == kindBlob {
				out[r][i] = c.Sum
			} else {
				out[r][i] = c.Text
			}
		}
	}
	return out, nil
}
