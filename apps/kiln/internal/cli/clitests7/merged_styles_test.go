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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// mergedStyles are the models the kinds merged into another as styles made as kinds of their own, recorded from the last kiln that had them (commit dcc983656): each style with its defaults and with every other flag set.
//
//go:embed testdata/merged_styles.jsonl
var mergedStyles []byte

type mergedStyle struct {
	// Old is the removed command's name in clicore.MergedCommands and Was the arguments the model was recorded with.
	Old, Was string
	// Kind and Args are what makes the model now.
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
	kinds := map[string]bool{}
	for _, s := range all {
		kinds[s.Old] = true
		t.Run(s.Kind+" "+s.Args, func(t *testing.T) {
			t.Parallel()
			out := filepath.Join(t.TempDir(), "out.glb")
			args := strings.Fields(s.Args)
			code, stdout, stderr := clitest1.RunCapture(t, slices.Concat([]string{"gen", "mesh", s.Kind}, args, []string{"-json", "-o", out})...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d, %s%s", code, stdout, stderr)
			}
			var report struct{ Style string }
			if err := json.Unmarshal([]byte(stdout), &report); err != nil || report.Style != args[1] {
				t.Errorf("the report names style %q, %v; want %q", report.Style, err, args[1])
			}
			got := shapeOf(t, out)
			near := func(a, b [3]float64) bool {
				return !slices.ContainsFunc([]int{0, 1, 2}, func(i int) bool { return math.Abs(a[i]-b[i]) > 1e-3 })
			}
			if got.Vertices != s.Vertices || got.Triangles != s.Triangles || got.Materials != s.Materials || !near(got.Min, s.Min) || !near(got.Max, s.Max) {
				t.Errorf("got %+v, want what kiln gen mesh %s %s made: %+v", got, strings.TrimPrefix(s.Old, "mesh"), s.Was, s.modelShape)
			}
		})
	}
	for old := range kinds {
		m, ok := clicore.MergedInto(old)
		if !ok {
			t.Errorf("%s is not in the table of merged commands", old)
			continue
		}
		code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", strings.TrimPrefix(old, "mesh"), "-o", filepath.Join(t.TempDir(), "out.glb"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "kiln "+m.Into) || !strings.Contains(stderr, "-style ") {
			t.Errorf("kiln gen mesh %s: exit %d, %q; want exit 2 and the style of kiln %s to run", strings.TrimPrefix(old, "mesh"), code, stderr, m.Into)
		}
	}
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
