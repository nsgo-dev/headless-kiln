package blendgeo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestImageNodes holds the colours Image Texture samples to 5e-5, since Blender's sRGB decoding is up to 2e-5 from the exact curve kiln uses.
func TestImageNodes(t *testing.T) {
	checkFixture(t, "images/image_b52", func(_, attr string) float64 {
		if strings.HasSuffix(attr, "_c") {
			return 5e-5
		}
		return floatTol
	})
}

// TestImageNodesReportUnreadFiles checks that the image fixture's files that are not there, which TestImageNodes holds to Blender's zero, are reported through Modifier.Warn, and no others: the missing image's and the sequence's frames before its first file and after its last.
func TestImageNodesReportUnreadFiles(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "images", "image_b52.blend"))
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside("images/image_b52")})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range sc.Objects {
		for _, md := range o.Modifiers {
			if md.Kind != "nodes" {
				continue
			}
			var warned []string
			md.Warn = func(detail string) { warned = append(warned, detail) }
			if _, err := gn.EvalModifierGeometry(env, o, o.Mesh, md); err != nil {
				t.Fatal(err)
			}
			want := []string{"seq_0000.png", "seq_0004.png", "Missing.png"}
			if len(warned) != len(want) {
				t.Fatalf("%s: warnings %q, want one for each of %q", o.Name, warned, want)
			}
			for i, w := range want {
				if !strings.Contains(warned[i], w) {
					t.Errorf("%s: warning %q, want one naming %s", o.Name, warned[i], w)
				}
			}
			return
		}
	}
	t.Fatal("no Geometry Nodes modifier")
}
