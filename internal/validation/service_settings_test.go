package validation

import "testing"

func TestIconDocumentShape(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`
	if !validIcon("\n" + svg + "\n") {
		t.Fatal("valid SVG rejected")
	}
	for _, doc := range []string{svg + svg, `<html/>`, `<svg xmlns="urn:other"/>`, "text" + svg, svg + "text"} {
		if validIcon(doc) {
			t.Errorf("accepted invalid image document %q", doc)
		}
	}
}
