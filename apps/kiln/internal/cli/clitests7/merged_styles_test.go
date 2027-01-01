package clitests7

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// mergedStyles are the models the kinds merged into another as styles made as kinds of their own, recorded from the last kiln that had them (commit dcc983656, and ec7cb0116 from meshbarcounter on): each style with its defaults and with every other flag set. Vertices includes those that sceneuvupright.Mesh has since added where the texture of a ring starts over, the chests are recorded anew from when their hidden sides were closed, and the vertices and triangles of the kits are those since their open parts were and the handles of their pots became one tube.
//
//go:embed testdata/merged_styles.jsonl
var mergedStyles []byte

type mergedStyle struct {
	// Old is the removed command's name in clicore.MergedCommands, without the prefix mesh for one of the kits, and Was the arguments the model was recorded with.
	Old, Was string
	// Kind and Args are what makes the model now; Args starts with the flag that picks the style, -style or -type, and the style.
	Kind, Args string
	modelShape
}

// modelShape is what tells one generated model from another on any architecture.
type modelShape struct {
	Vertices, Triangles int
	Materials           string
	Min, Max            [3]float64
}

// TestMergedStyles holds the styles that were kinds of their own to the models those kinds made, their report to the style asked for, and the old names to exit 2 with the style that makes their default model.
func TestMergedStyles(t *testing.T) {
	var all []mergedStyle
	for dec := json.NewDecoder(bytes.NewReader(mergedStyles)); dec.More(); {
		var s mergedStyle
		if err := dec.Decode(&s); err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	picks := map[string]string{} // the flag that picks the style, by old name
	for _, s := range all {
		picks[s.Old] = strings.Fields(s.Args)[0]
		family, was := mergedKind(s.Old)
		t.Run(s.Kind+" "+s.Args, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "out.glb")
			args := strings.Fields(s.Args)
			code, stdout, stderr := clitest1.RunCapture(t, slices.Concat([]string{"gen", family, s.Kind}, args, []string{"-json", "-o", out})...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d, %s%s", code, stdout, stderr)
			}
			var report map[string]any
			if err := json.Unmarshal([]byte(stdout), &report); err != nil || report[args[0][1:]] != args[1] {
				t.Errorf("the report names style %q, %v; want %q", report[args[0][1:]], err, args[1])
			}
			got := shapeOf(t, out)
			// Surfaces that shared a plane have been lifted apart since, by less than a thousandth of the model's size.
			slack := 0.0
			for i := range 3 {
				slack = max(slack, (s.Max[i]-s.Min[i])*1e-3, 1e-3)
			}
			near := func(a, b [3]float64) bool {
				return !slices.ContainsFunc([]int{0, 1, 2}, func(i int) bool { return math.Abs(a[i]-b[i]) > slack })
			}
			if got.Vertices != s.Vertices || got.Triangles != s.Triangles || got.Materials != s.Materials || !near(got.Min, s.Min) || !near(got.Max, s.Max) {
				t.Errorf("got %+v, want what kiln gen %s %s %s made: %+v", got, family, was, s.Was, s.modelShape)
			}
		})
	}
	for old := range picks {
		m, ok := clicore.MergedInto(old)
		if !ok {
			t.Errorf("%s is not in the table of merged commands", old)
			continue
		}
		family, was := mergedKind(old)
		code, _, stderr := clitest1.RunCapture(t, "gen", family, was, "-o", filepath.Join(t.TempDir(), "out.glb"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "kiln "+m.Into) || !strings.Contains(stderr, "run it with "+picks[old]+" ") {
			t.Errorf("kiln gen %s %s: exit %d, %q; want exit 2 and the style of kiln %s to run", family, was, code, stderr, m.Into)
		}
		if !slices.ContainsFunc(cligen.Search(was, ""), func(found cligen.Match) bool { return found.Name() == m.Into }) {
			t.Errorf("kiln gen -search %s does not find kiln %s", was, m.Into)
		}
	}
}

// mergedKind returns the family and kind of the generator whose name in clicore.MergedCommands is old.
func mergedKind(old string) (family, kind string) {
	if kind, ok := strings.CutPrefix(old, cligen.Mesh); ok {
		return cligen.Mesh, kind
	}
	return cligen.Kit, old
}

// shapeOf reads the shape of the .glb file at path from its JSON chunk.
func shapeOf(t *testing.T, path string) modelShape {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Accessors []struct {
			Count    int
			Min, Max []float64
		}
		Materials []struct{ Name string }
		Meshes    []struct {
			Primitives []struct {
				Attributes        map[string]int
				Indices, Material int
			}
		}
	}
	if err := json.Unmarshal(data[20:20+binary.LittleEndian.Uint32(data[12:])], &doc); err != nil {
		t.Fatal(err)
	}
	s := modelShape{Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	var materials []string
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			position := doc.Accessors[p.Attributes["POSITION"]]
			s.Vertices += position.Count
			s.Triangles += doc.Accessors[p.Indices].Count / 3
			materials = append(materials, doc.Materials[p.Material].Name)
			for i := range 3 {
				s.Min[i] = min(s.Min[i], position.Min[i])
				s.Max[i] = max(s.Max[i], position.Max[i])
			}
		}
	}
	s.Materials = strings.Join(materials, ",")
	return s
}
