package pdfinvoice

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"papierleicht.de/core/model"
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
	// Accents are the accent colors a company can choose for its documents, by
	// the id in its design. White text is legible on each of them.
	Accents = map[string]string{
		"blue": "#2f5f9e", "navy": "#27446b", "bordeaux": "#8c2f3f",
		"plum": "#6b4a7d", "copper": "#96521f", "graphite": "#454c50",
	}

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

// panelColor is the light tone of the accent color in the stylesheet.
const panelColor = "#edf3f2"

// neutral are the text and line colors beside an accent other than the
// program's own, and of the plain design, which uses no accent.
var neutral = Colors{Ink: "#262b2e", Muted: "#596267", Border: "#d6dadd"}

// documentColors are the colors of the issuer's documents.
func documentColors(issuer *model.Company) Colors {
	c := CurrentColors()
	if issuer == nil {
		return c
	}
	accent := Accents[issuer.Design.Accent]
	if issuer.Design.Layout == model.DesignPlain {
		accent = neutral.Ink
	}
	if accent != "" {
		c.Accent, c.Ink, c.Muted, c.Border = accent, neutral.Ink, neutral.Muted, neutral.Border
	}
	return c
}

// colored puts the colors of the issuer's documents into a stylesheet
// written with the app's colors.
func colored(css string, issuer *model.Company) string {
	c := documentColors(issuer)
	if c == AppColors {
		return css
	}
	return strings.NewReplacer(AppColors.Ink, c.Ink, AppColors.Accent, c.Accent, AppColors.Muted, c.Muted,
		AppColors.Border, c.Border, AppColors.Tint, c.Tint, panelColor, lightened(c.Accent)).Replace(css)
}

// lightened is a light tone of a color for areas behind text.
func lightened(hex string) string {
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		return panelColor
	}
	tone := func(shift uint) uint64 { return uint64(math.Round(float64(n>>shift&255)*0.09 + 255*0.91)) }
	return fmt.Sprintf("#%02x%02x%02x", tone(16), tone(8), tone(0))
}
