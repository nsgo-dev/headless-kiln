package diag

import (
	"fmt"
	"strings"
	"testing"
)

func thin(line int, name string, mm float64) Diagnostic {
	return Diagnostic{Severity: Warning, Code: "thin-feature", File: "a.sculpt.yaml", Line: line, Column: 5, Message: fmt.Sprintf("primitive %q is %.1f mm thick, under the 4 mm the grid can hold", name, mm), Fix: "make it thicker or raise resolution"}
}

func written(ds []Diagnostic, full bool) string {
	var b strings.Builder
	Write(&b, ds, full)
	return b.String()
}

// TestWriteGroups checks that findings of one kind take one full line and a short one for each other place, errors come first, and what is wrong once is written once.
func TestWriteGroups(t *testing.T) {
	ds := []Diagnostic{
		thin(4, "ear", 1.5),
		{Severity: Info, Code: "scale-note", Message: "the model is 2 m tall"},
		thin(9, "claw", 2),
		{Severity: Error, Code: "schema", File: "a.sculpt.yaml", Line: 2, Message: `unknown key "colour"`, Fix: "write color: '#rrggbb'"},
		thin(12, "horn", 3.5),
	}
	want := `a.sculpt.yaml:2: error schema: unknown key "colour"; fix: write color: '#rrggbb'
a.sculpt.yaml:4:5: warning thin-feature: primitive "ear" is 1.5 mm thick, under the 4 mm the grid can hold; fix: make it thicker or raise resolution
  2 more like it:
    9:5 "claw", 2.0 mm thick
    12:5 "horn", 3.5 mm thick
1 note not shown: scale-note (-full shows them)
`
	if got := written(ds, false); got != want {
		t.Errorf("Write:\n%s\nwant:\n%s", got, want)
	}
}

// TestWriteKeepsListsWhole checks that a vector that differs is shown whole, not the numbers of it that do, and that what the fix says is told from the message.
func TestWriteKeepsListsWhole(t *testing.T) {
	rot := func(line int, deg, rad string) Diagnostic {
		return Diagnostic{Severity: Warning, Code: "radians-expected", File: "a.yaml", Line: line, Message: "rot: " + deg + " is more than a full turn; rot is in radians", Fix: "write rot: " + rad + ", the same in radians"}
	}
	got := written([]Diagnostic{rot(3, "[0, 90, 0]", "[0, 1.5708, 0]"), rot(7, "[90, 0, 0]", "[1.5708, 0, 0]")}, false)
	if want := "    7 [90, 0, 0]; fix: [1.5708, 0, 0]\n"; !strings.HasSuffix(got, want) {
		t.Errorf("Write:\n%s\nwant the last line %q", got, want)
	}
}

// TestWriteShortLines checks that the short line of a place says enough to act on: both of a pair of names although one is in every finding, what each number is, and whole parentheses.
func TestWriteShortLines(t *testing.T) {
	gap := func(mm, a, b string) Diagnostic {
		return Diagnostic{Severity: Warning, Code: "cad", Message: "near-gap of " + mm + " mm between parts \"" + a + "\" and \"" + b + "\"", Fix: "snap the parts flush"}
	}
	detail := func(prim, scale, octaves, voxel, res, setting, to string) Diagnostic {
		return Diagnostic{Severity: Warning, Code: "detail", Message: prim + " (fbm, scale " + scale + " m, " + octaves + " octaves) needs voxels of " + voxel + " m or less, but resolution " + res + " is coarser", Fix: "set " + setting + " to " + to + " or more"}
	}
	for _, tc := range []struct {
		ds   []Diagnostic
		want string
	}{
		{[]Diagnostic{gap("0.498", "diamond", "pearl"), gap("0.737", "diamond", "gem")}, "    near-gap of 0.737 mm, \"diamond\", \"gem\"\n"},
		{[]Diagnostic{gap("0.5", "a", "b"), gap("0.5", "c", "c")}, "    \"c\", \"c\"\n"},
		{[]Diagnostic{detail("beak", "0.072", "3", "0.009", "230", "resolution", "297"), detail("brow", "0.06", "2", "0.0075", "48", "group \"g\"'s resolution", "356")}, "    brow, scale 0.06 m, 2 octaves, voxels of 0.0075 m, resolution 48; fix: group \"g\"'s, resolution to 356\n"},
	} {
		if got := written(tc.ds, false); !strings.HasSuffix(got, tc.want) {
			t.Errorf("Write:\n%s\nwant the last line %q", got, tc.want)
		}
	}
	if got := dropUnmatched("a(b).c (fbm, x) y)"); got != "a(b).c (fbm, x) y" {
		t.Errorf("dropUnmatched: %q", got)
	}
}

// TestWriteFull checks that -full writes every finding whole, notes included and errors first.
func TestWriteFull(t *testing.T) {
	ds := []Diagnostic{thin(4, "ear", 1.5), {Severity: Info, Code: "scale-note", Message: "the model is 2 m tall"}, thin(9, "claw", 2), {Severity: Error, Code: "schema", Message: "bad"}}
	got := strings.Split(strings.TrimSpace(written(ds, true)), "\n")
	if len(got) != len(ds) || !strings.Contains(got[0], "error schema") || !strings.Contains(got[3], "scale-note") || !strings.Contains(got[2], `"claw" is 2.0 mm thick`) {
		t.Errorf("full: %q", got)
	}
}

// TestWriteCapsPlaces checks that a long list is cut, says how many are left out and with which flag they are listed, and that the numbers add up.
func TestWriteCapsPlaces(t *testing.T) {
	var ds []Diagnostic
	for i := range 40 {
		ds = append(ds, thin(i+1, fmt.Sprintf("p%d", i), 1+float64(i)/10))
	}
	got := written(ds, false)
	if n := strings.Count(got, "\n"); n != 1+1+maxPlaces+1 || !strings.Contains(got, "39 more like it:") || !strings.Contains(got, fmt.Sprintf("and %d more (-full lists them)", 39-maxPlaces)) {
		t.Errorf("%d lines:\n%s", n, got)
	}
}

// TestWriteKeepsUnlikeApart checks that findings of one code that say different things are not folded into one.
func TestWriteKeepsUnlikeApart(t *testing.T) {
	ds := []Diagnostic{
		{Severity: Error, Code: "schema", Message: `unknown key "zz"; its keys are a, b`},
		{Severity: Error, Code: "schema", Message: "version is 3; kiln reads files of version 1", Fix: "set version: 1"},
	}
	if got := written(ds, false); strings.Contains(got, "more like it") || strings.Count(got, "\n") != 2 {
		t.Errorf("unlike findings folded:\n%s", got)
	}
}

// TestIsNote checks what is left to the count: infos, and warnings that ask for nothing.
func TestIsNote(t *testing.T) {
	for _, tc := range []struct {
		d    Diagnostic
		want bool
	}{
		{Diagnostic{Severity: Info}, true},
		{Diagnostic{Severity: Warning, Fix: "nothing: this is how a rim meets a lens"}, true},
		{Diagnostic{Severity: Warning, Fix: "move it"}, false},
		{Diagnostic{Severity: Error, Fix: "nothing"}, false},
	} {
		if IsNote(tc.d) != tc.want {
			t.Errorf("IsNote(%+v) = %v", tc.d, !tc.want)
		}
	}
}
