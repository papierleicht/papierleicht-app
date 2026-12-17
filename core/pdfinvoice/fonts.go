package pdfinvoice

import (
	"strings"

	"github.com/boxesandglue/boxesandglue/frontend"
	"github.com/boxesandglue/htmlbag/fonts/crimsonprobold"
	"github.com/boxesandglue/htmlbag/fonts/crimsonproregular"
	"papierleicht.de/core/model"
)

// documentFont is a typeface the documents can be set in besides the
// standard one, TeX Gyre Heros, which htmlbag brings as "sans". The family
// must not be a generic CSS name such as "serif": the preview would take the
// browser's own typeface for it.
type documentFont struct {
	id            string
	family        string
	name          string
	regular, bold []byte
}

// Crimson Pro is the same face htmlbag ships (SIL OFL, docs/pdf-licenses).
var documentFonts = []documentFont{
	{id: model.FontSerif, family: "crimsonpro", name: "CrimsonPro", regular: crimsonproregular.TTF, bold: crimsonprobold.TTF},
}

// addDocumentFonts registers the choosable typefaces with the renderer. Only
// a face that is used ends up in the PDF.
func addDocumentFonts(fe *frontend.Document) error {
	for _, font := range documentFonts {
		family := fe.NewFontFamily(font.family)
		if err := family.AddMember(&frontend.FontSource{Data: font.regular, Name: font.name + " Regular"}, 400, frontend.FontStyleNormal); err != nil {
			return err
		}
		if err := family.AddMember(&frontend.FontSource{Data: font.bold, Name: font.name + " Bold"}, 700, frontend.FontStyleNormal); err != nil {
			return err
		}
	}
	return nil
}

// styled is a stylesheet in the colors and the typeface of the issuer's
// documents. A chosen typeface falls back to the standard one for every
// character it lacks, in the PDF as in the preview.
func styled(css string, issuer *model.Company) string {
	css = colored(css, issuer)
	if issuer == nil {
		return css
	}
	for _, font := range documentFonts {
		if font.id == issuer.Design.Font {
			return strings.ReplaceAll(css, "font-family: sans;", "font-family: "+font.family+", sans;")
		}
	}
	return css
}
