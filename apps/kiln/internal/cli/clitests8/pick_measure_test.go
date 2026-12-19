package clitests8

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestInspectPickMeasureMeshAndTrackStats(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "pm.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: PickMeasure
layers:
  - name: main
    objects:
      - id: cam
        posZ: 5
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.6
        light:
          kind: directional
      - id: left_box
        x: -1.5
        mesh: box
      - id: right_box
        x: 1.5
        mesh: box
      - id: center_box
        mesh: box
`)

	// Validation.
	if code, _, _ := clitest1.RunCapture(t, "inspect", scenePath, "-pick", "9999,0", "-size", "64x64"); code != clicore.ExitUsage {
		t.Errorf("-pick out of bounds: exit %d, want ExitUsage", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "inspect", scenePath, "-measure", "left_box,missing"); code != clicore.ExitUsage {
		t.Errorf("-measure unknown id: exit %d, want ExitUsage", code)
	}

	// Pick center pixel (hits center_box at z=0.5, distance=4.5, normal [0,0,1]) and top-left corner (miss), plus measure left_box -> right_box (1m boxes at x=-1.5 and x=+1.5 -> surface distance 2.0 m!).
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", scenePath, "-size", "64x64", "-nodes", "-pick", "32,32;0,0", "-measure", "left_box,right_box", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect pick+measure: exit %d, stderr=%s", code, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Picks) != 2 {
		t.Fatalf("picks = %+v, want 2", doc.Picks)
	}
	if !doc.Picks[0].Hit || doc.Picks[0].Object != "center_box" {
		t.Errorf("pick[0] = %+v, want hit center_box", doc.Picks[0])
	}
	if math.Abs(doc.Picks[0].Distance-4.5) > 0.05 {
		t.Errorf("pick[0].Distance = %g, want ~4.5", doc.Picks[0].Distance)
	}
	if doc.Picks[1].Hit {
		t.Errorf("pick[1] (corner) hit %+v, want miss", doc.Picks[1])
	}
	if doc.Measure == nil || doc.Measure.Touching || math.Abs(doc.Measure.Distance-2.0) > 1e-3 {
		t.Errorf("measure = %+v, want distance 2.0, touching false", doc.Measure)
	}
	// Mesh vertex/UV counts populated.
	if doc.Scene.Counts == nil || doc.Scene.Counts.Vertices == 0 {
		t.Errorf("counts = %+v, want non-zero vertices", doc.Scene.Counts)
	}
	foundBox := false
	for _, n := range doc.Nodes {
		if n.ID == "center_box" {
			foundBox = true
			if n.Vertices == 0 || n.HasUV == nil || !*n.HasUV {
				t.Errorf("center_box node stats = %+v", n)
			}
		}
	}
	if !foundBox {
		t.Error("center_box missing from nodes")
	}

	// Track speed stats with -track.
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")
	code, stTrack, stderr := clitest1.RunCapture(t, "inspect", spinScene, "-anim", spinCut, "-fps", "12", "-track", "crate", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect track: exit %d, stderr=%s", code, stderr)
	}
	var docT cliassemble3.InspectResult
	clitest1.DecodeOne(t, stTrack, &docT)
	ts, ok := docT.TrackStats["crate"]
	if !ok || ts.TotalDistance <= 0 || ts.MaxSpeed <= 0 || ts.PeakFrame < 1 {
		t.Errorf("trackStats[crate] = %+v, want positive distance/speed and peakFrame", ts)
	}
}
