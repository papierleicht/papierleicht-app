package pdfinvoice

import (
	_ "embed"
	"strings"

	"github.com/boxesandglue/boxesandglue/frontend"
	"papierleicht.de/core/model"
)

// Open Sans (SIL Open Font License 1.1), the static instances of
// github.com/googlefonts/opensans at 6cbc400; license in docs/pdf-licenses.
var (
	//go:embed fonts/OpenSans-Regular.ttf
	openSansRegular []byte
	//go:embed fonts/OpenSans-Bold.ttf
	openSansBold []byte
)

// documentFont is a typeface the documents can be set in besides the
// standard one, TeX Gyre Heros, which htmlbag brings as "sans".
type documentFont struct {
	id            string
	family        string
	name          string
	regular, bold []byte
}

var documentFonts = []documentFont{
	{id: model.FontOpenSans, family: "opensans", name: "Open Sans", regular: openSansRegular, bold: openSansBold},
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
