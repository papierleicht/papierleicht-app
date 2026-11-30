package pdfinvoice

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// Colors are the colors of the documents and of the invoice preview: the
// text and lines (Ink), the eyebrow, the line under the head and framed
// clauses (Accent), labels and small print (Muted), rules between rows
// (Border) and the "Entwurf" across a draft (Tint). Each is "#rrggbb"; an
// empty one keeps the app's.
//
// EXPERIMENTAL, like the rest of what editions use.
type Colors struct {
	Ink    string
	Accent string
	Muted  string
	Border string
	Tint   string
}

// AppColors are the documents' own colors.
var AppColors = Colors{Ink: "#293f3a", Accent: "#397e6b", Muted: "#586b63", Border: "#d2dbd1", Tint: "#e3eae5"}

var (
	colorsMu  sync.RWMutex
	colorsNow = AppColors
	hexColor  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Check reports a color that is not written as "#rrggbb".
func (c Colors) Check() error {
	for name, v := range map[string]string{"Ink": c.Ink, "Accent": c.Accent, "Muted": c.Muted, "Border": c.Border, "Tint": c.Tint} {
		if v != "" && !hexColor.MatchString(v) {
			return fmt.Errorf("color %s %q is not #rrggbb", name, v)
		}
	}
	return nil
}

// SetColors sets the colors of every document rendered from now on, for
// the whole program; documents already stored keep theirs. The zero value
// restores the app's colors.
func SetColors(c Colors) error {
	if err := c.Check(); err != nil {
		return err
	}
	pick := func(v, app string) string {
		if v == "" {
			return app
		}
		return strings.ToLower(v)
	}
	colorsMu.Lock()
	defer colorsMu.Unlock()
	colorsNow = Colors{Ink: pick(c.Ink, AppColors.Ink), Accent: pick(c.Accent, AppColors.Accent), Muted: pick(c.Muted, AppColors.Muted),
		Border: pick(c.Border, AppColors.Border), Tint: pick(c.Tint, AppColors.Tint)}
	return nil
}

// CurrentColors are the colors documents are rendered with.
func CurrentColors() Colors {
	colorsMu.RLock()
	defer colorsMu.RUnlock()
	return colorsNow
}

// colored puts the current colors into a stylesheet written with the
// app's colors.
func colored(css string) string {
	c := CurrentColors()
	if c == AppColors {
		return css
	}
	return strings.NewReplacer(AppColors.Ink, c.Ink, AppColors.Accent, c.Accent, AppColors.Muted, c.Muted,
		AppColors.Border, c.Border, AppColors.Tint, c.Tint).Replace(css)
}
