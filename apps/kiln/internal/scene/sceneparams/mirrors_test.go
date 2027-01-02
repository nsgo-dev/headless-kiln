package sceneparams

import (
	"strings"
	"testing"
)

// TestPrimitiveNamesItsMirrorPlane writes mirror: x on a primitive, with the plane on the document and without.
func TestPrimitiveNamesItsMirrorPlane(t *testing.T) {
	const prims = `version: 1
primitives:
  - {name: body, shape: sphere, radius: 0.1}
  - {name: ear, shape: sphere, radius: 0.03, pos: [0.1, 0.1, 0], mirror: X}
  - {name: nose, shape: sphere, radius: 0.02, mirror: false}
`
	said := func(src string) []string {
		doc, ds := ParseSculpt("a.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("%+v\n%s", ds, src)
		}
		got := []string{doc.Mirror}
		for _, p := range doc.Primitives {
			switch {
			case p.Mirror == nil:
				got = append(got, "unsaid")
			case *p.Mirror:
				got = append(got, "true")
			default:
				got = append(got, "false")
			}
		}
		return got
	}
	for src, want := range map[string]string{
		prims:                 "x false true false",
		prims + "mirror: x\n": "x unsaid true false",
		strings.Replace(prims, "mirror: X", "mirror: true", 1) + "mirror: z\n": "z unsaid true false",
	} {
		if got := strings.Join(said(src), " "); got != want {
			t.Errorf("mirrors %q, want %q, of\n%s", got, want, src)
		}
	}
	_, ds := ParseSculpt("a.sculpt.yaml", []byte(prims+"mirror: z\n"))
	if len(ds) != 1 || ds[0].Line != 4 || ds[0].Column == 0 || ds[0].Field != "primitives[1].mirror" || ds[0].Message != `mirror must be true or false, not "X"` || !strings.Contains(ds[0].Fix, "mirror: x") {
		t.Errorf("another plane than the document's: %+v", ds)
	}
}

// TestWrongValueNamesItsKey gives keys values of another type: each is reported once, where it stands and by name.
func TestWrongValueNamesItsKey(t *testing.T) {
	_, ds := ParseSculpt("a.sculpt.yaml", []byte(`version: 1
resolution: [64]
primitives:
  - {name: body, shape: sphere, radius: 0.1, sharp: maybe, k: {a: 1}}
`))
	var got []string
	for _, d := range ds {
		if d.Line == 0 || d.Column == 0 {
			t.Errorf("%+v stands nowhere", d)
		}
		got = append(got, d.Message)
	}
	if want := "resolution must be a whole number, not a list|sharp must be true or false, not \"maybe\"|k must be a number, not a mapping"; strings.Join(got, "|") != want {
		t.Errorf("said %q, want %q", strings.Join(got, "|"), want)
	}
}
