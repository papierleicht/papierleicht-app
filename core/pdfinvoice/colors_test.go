package pdfinvoice

import (
	"strings"
	"testing"
)

func TestDocumentsTakeTheColorsSetForThem(t *testing.T) {
	t.Cleanup(func() { _ = SetColors(Colors{}) })
	if colored(invoiceCSS, nil) != invoiceCSS || CurrentColors() != AppColors {
		t.Fatal("the app's colors change the stylesheet")
	}
	steel := Colors{Ink: "#20262C", Accent: "#4a5868", Muted: "#5a6570", Border: "#d3d8de"}
	if err := SetColors(steel); err != nil {
		t.Fatal(err)
	}
	css := colored(invoiceCSS+pdfCSS+documentCSS+plainCSS, nil)
	for _, app := range []string{AppColors.Ink, AppColors.Accent, AppColors.Muted, AppColors.Border} {
		if strings.Contains(css, app) {
			t.Errorf("%s is still in the stylesheet", app)
		}
	}
	if !strings.Contains(css, "#20262c") || !strings.Contains(css, "#4a5868") {
		t.Error("the new colors are missing")
	}
	if CurrentColors().Tint != AppColors.Tint {
		t.Error("a color left out does not keep the app's")
	}
	if _, err := RenderDocument(documentCompany(t, false), Document{Title: "Kaufvertrag", Draft: true, Blocks: []Block{Notice{Title: "x", Text: Plain("y")}}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Colors{{Ink: "steelblue"}, {Accent: "#4a586"}, {Tint: "4a5868"}} {
		if err := SetColors(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if CurrentColors().Accent != "#4a5868" {
		t.Error("a refused setting changed the colors")
	}
	if err := SetColors(Colors{}); err != nil || CurrentColors() != AppColors {
		t.Fatal("the zero value does not restore the app's colors")
	}
}
