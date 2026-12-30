package sceneassembly

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

// TestStrictSchemaErrors holds the schema errors of sculpt, assembly and reference files to one shape: an unknown key on its line and column with the key it likely means and no Go type name, a vector of the wrong length on its line without hiding the file's other errors.
func TestStrictSchemaErrors(t *testing.T) {
	type want struct {
		line, col       int
		field, msg, fix string
	}
	for _, tc := range []struct {
		name, src string
		parse     func(file string, data []byte) []diag.Diagnostic
		want      []want
	}{
		{"sculpt", "version: 1\nprimitives:\n  - shape: sphere\n    pos: [0, 0, 0]\n    radus: 0.1\n  - shape: capsule\n    a: [0, 0]\n    b: [0, 1, 0]\n    radius: big\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds },
			[]want{{5, 5, "primitives[0].radus", `unknown key "radus"`, `did you mean "radius"?`}, {7, 8, "primitives[1].a", "a must have 3 values, got 2", "write a: [x, y, z]"}, {9, 0, "", "cannot read big", ""}}},
		{"sculpt long vector", "version: 1\nprimitives:\n  - shape: box\n    pos: [0, 0, 0, 1]\n    size: [1, 1, 1]\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds },
			[]want{{4, 10, "primitives[0].pos", "pos must have 3 values, got 4", "write pos: [x, y, z]"}}},
		{"sculpt alias", "version: 1\nprimitives:\n  - shape: sphere\n    position: [0, 0, 0]\n    radius: 0.1\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds },
			[]want{{4, 5, "primitives[0].position", `unknown key "position"`, "write pos: [x, y, z]"}}},
		{"sculpt far key", "version: 1\nzzzzzzzz: 1\nprimitives: []\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds },
			[]want{{2, 1, "zzzzzzzz", `unknown key "zzzzzzzz"`, "kiln spec sculpt shows the keys"}}},
		{"assembly", "version: 1\nnmae: x\nparts: []\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := ParseAssembly(f, d); return ds },
			[]want{{2, 1, "nmae", `unknown key "nmae"`, `did you mean "name"?`}}},
		{"reference", "version: 1\nviewz: []\n",
			func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseReference(f, d); return ds },
			[]want{{2, 1, "viewz", `unknown key "viewz"`, `did you mean "views"?`}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := tc.parse("a.yaml", []byte(tc.src))
			if len(ds) != len(tc.want) {
				t.Fatalf("got %d diagnostics, want %d: %v", len(ds), len(tc.want), ds)
			}
			for i, w := range tc.want {
				d := ds[i]
				if d.Severity != diag.Error || d.Code != diag.CodeSchema || d.Line != w.line || d.Column != w.col || d.Field != w.field || !strings.HasPrefix(d.Message, w.msg) || d.Fix != w.fix {
					t.Errorf("diagnostic %d = %s, want %d:%d %s %q; fix %q (field %q)", i, d.String(), w.line, w.col, w.field, w.msg, w.fix, d.Field)
				}
				if strings.Contains(d.String(), "scene.") || strings.Contains(d.String(), "authoring.md") {
					t.Errorf("diagnostic %d names a Go type or a doc a binary install lacks: %s", i, d.String())
				}
			}
		})
	}
}
