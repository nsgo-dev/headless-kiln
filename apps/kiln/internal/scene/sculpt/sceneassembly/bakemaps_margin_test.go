package sceneassembly

import (
	"testing"
)

func TestParseBakeMarginType(t *testing.T) {
	for in, want := range map[string]BakeMarginType{"": BakeMarginExtend, "extend": BakeMarginExtend, " Adjacent ": BakeMarginAdjacent} {
		got, err := ParseBakeMarginType(in)
		if err != nil || got != want {
			t.Fatalf("ParseBakeMarginType(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseBakeMarginType("dilate"); err == nil {
		t.Fatal("expected an error for an unknown margin type")
	}
}
