package assets

import "testing"

// TestSidecarCredit checks the credit a sidecar gives NSGo Game: the library stands in for a missing author, fields are folded to one line, and a licence that is not an SPDX expression is refused, since game release would refuse it too.
func TestSidecarCredit(t *testing.T) {
	sc := &Sidecar{Source: "nasa", ID: "x", License: PublicDomain, Page: "https://example.com/x", Attribution: "  \"X\" (https://example.com/x), public domain \n"}
	c, err := sc.Credit()
	if err != nil {
		t.Fatal(err)
	}
	if c.Author != "nasa" || c.License != PublicDomain || c.Source != sc.Page || c.Notice != "\"X\" (https://example.com/x), public domain" {
		t.Errorf("credit %+v", c)
	}
	sc.Author = "Jane\n Doe"
	if c, _ := sc.Credit(); c.Author != "Jane Doe" {
		t.Errorf("author %q, want one line", c.Author)
	}
	sc.License = "Public Domain"
	if _, err := sc.Credit(); err == nil {
		t.Error("a licence that is not an SPDX expression was accepted")
	}
}
