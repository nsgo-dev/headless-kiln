package sceneclothedit2

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptShellErrors checks the values a separate group refuses.
func TestSculptShellErrors(t *testing.T) {
	base := "version: 1\ngroups:\n  - {name: g%s}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}\n  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.1, group: g}\n%s"
	for _, tc := range []struct {
		group, extra, field, want string
	}{
		{", surface: separate, op: subtract", "", "groups[0].surface", "subtract"},
		{", surface: separate, op: intersect", "", "groups[0].surface", "intersect"},
		{", surface: glued", "", "groups[0].surface", "fused or separate"},
		{", surface: separate, resolution: 8", "", "groups[0].resolution", "between 12 and 1024"},
		{", surface: separate, resolution: 2048", "", "groups[0].resolution", "between 12 and 1024"},
		{", resolution: 64", "", "groups[0].resolution", "surface: separate"},
		{", shells: member", "", "groups[0].shells", "surface: separate"},
		{", blend: true", "", "groups[0].blend", "surface: separate"},
		{", surface: separate, shells: each", "", "groups[0].shells", "group or member"},
		{", surface: separate, smooth: 60", "", "groups[0].smooth", "between 0 and 50"},
		{", smooth: 2", "", "groups[0].smooth", "surface: separate"},
		{", surface: separate, shells: member", "  - {shape: sphere, op: subtract, pos: [0.35, 0, 0], radius: 0.05, group: g}\n", "primitives[2].op", "shells: member"},
	} {
		src := fmt.Sprintf(base, tc.group, tc.extra)
		doc, ds := sceneparams.ParseSculpt("e.sculpt.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("%s: parse: %v", tc.group, ds)
		}
		_, err := CompileSculpt(doc, 0)
		var fe *scenesculpt.SculptFieldError
		if !errors.As(err, &fe) || fe.Field != tc.field || !strings.Contains(fe.Msg, tc.want) {
			t.Errorf("%s%s: got %v, want an error on %s mentioning %q", tc.group, tc.extra, err, tc.field, tc.want)
		}
	}
	// The main solid starts with its first primitive outside a separate group, which must be a union.
	src := "version: 1\ngroups:\n  - {name: g, surface: separate}\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, group: g}\n  - {shape: sphere, op: subtract, pos: [0.3, 0, 0], radius: 0.1}\n"
	doc, _ := sceneparams.ParseSculpt("e.sculpt.yaml", []byte(src))
	_, err := CompileSculpt(doc, 0)
	var fe *scenesculpt.SculptFieldError
	if !errors.As(err, &fe) || fe.Field != "primitives[1].op" {
		t.Errorf("got %v, want an error on primitives[1].op", err)
	}
}
