package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/playbounds"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// playboundsLevel is a 10 x 10 m floor block with its top at y 0, walled 3 m high on the west, north and south; its east edge at x 10 drops into the void.
const playboundsLevel = `version: 4
name: courtyard
layers:
  - name: main
    objects:
      - id: floor
        mesh: box
        x: 5
        "y": -2
        posZ: 5
        scaleX: 10
        scaleY: 4
        scaleZ: 10
      - id: west
        mesh: box
        x: -0.15
        "y": -0.5
        posZ: 5
        scaleX: 0.3
        scaleY: 7
        scaleZ: 10.6
      - id: north
        mesh: box
        x: 5
        "y": -0.5
        posZ: 10.15
        scaleX: 10
        scaleY: 7
        scaleZ: 0.3
      - id: south
        mesh: box
        x: 5
        "y": -0.5
        posZ: -0.15
        scaleX: 10
        scaleY: 7
        scaleZ: 0.3
`

func runPlaybounds(t *testing.T, args ...string) clipose.PlayboundsResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"playbounds"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln playbounds %v: exit %d, stderr %s, stdout %s", args, code, stderr.String(), stdout.String())
	}
	var res clipose.PlayboundsResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if !res.OK || res.Playbounds == nil {
		t.Fatalf("kiln playbounds %v: %s", args, stdout.String())
	}
	return res
}

func TestPlayboundsCLIScene(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(path, []byte(playboundsLevel), 0o644); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "bounds.json")
	glb := filepath.Join(dir, "sealed.glb")
	res := runPlaybounds(t, path, "-o", report, "-glb", glb, "-write-scene")
	pb := res.Playbounds
	if len(pb.Volumes) != 1 || len(pb.OutOfBounds) != 1 || pb.OutOfBounds[0].Kind != playbounds.LeakWalkOff || pb.KillZ != -5 || !pb.Sealed {
		t.Fatalf("result %+v", pb)
	}
	if res.Output != report || res.GLB != glb || res.Scene != path || res.Object != playbounds.Object {
		t.Errorf("outputs %+v", res)
	}
	var fromFile playbounds.Result
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fromFile); err != nil || len(fromFile.Volumes) != 1 || fromFile.Version != playbounds.Version {
		t.Fatalf("report %s: %v", data, err)
	}

	// The scene's volume stops a ray leaving over the open east edge, at the edge, but not one along the floor.
	sc, ds, err := climesh.LoadProjectScene(path, "", "")
	if err != nil || len(ds) > 0 {
		t.Fatalf("reload: %v %+v", err, ds)
	}
	phys, err := scenemodel.BuildPhysics(sc.Built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := phys.Bodies[playbounds.Object]
	if body == nil {
		t.Fatal("no body for the volumes")
	}
	for _, z := range []float32{1, 5, 9} {
		hit, ok := phys.World.RaycastFirst(physics3d.Vec3{X: 8, Y: 1, Z: z}, physics3d.Vec3{X: 12, Y: 1, Z: z})
		if !ok || hit.Body != body || math.Abs(float64(hit.Point.X)-10) > 1e-3 {
			t.Errorf("ray at z %v: hit %+v ok %v, want the volume at x 10", z, hit, ok)
		}
	}
	if hit, ok := phys.World.RaycastFirst(physics3d.Vec3{X: 5, Y: 1, Z: 5}, physics3d.Vec3{X: 9.9, Y: 1, Z: 5}); ok {
		t.Errorf("ray over the floor hit %+v", hit)
	}

	// The .glb carries the same box as a collision-only node.
	gsc, _, err := climesh.LoadMeshInput(glb)
	if err != nil {
		t.Fatal(err)
	}
	var boxes int
	for _, ns := range authormeshchest.ModelColliderShapes(gsc) {
		if !strings.HasPrefix(ns.Name, "playbounds_000") {
			continue
		}
		boxes++
		verts, _ := ns.Shape.Mesh()
		lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range verts {
			for k, c := range [3]float64{v.X, v.Y, v.Z} {
				lo[k], hi[k] = math.Min(lo[k], c), math.Max(hi[k], c)
			}
		}
		want := [2][3]float64{{10, -0.5, 0.4}, {10.5, 4, 9.6}}
		for k := range 3 {
			if math.Abs(lo[k]-want[0][k]) > 0.06 || math.Abs(hi[k]-want[1][k]) > 0.06 {
				t.Errorf("glb box spans %v to %v, want %v", lo, hi, want)
				break
			}
		}
	}
	if boxes != 1 {
		t.Errorf("%d playbounds boxes in the .glb", boxes)
	}

	// A rerun replaces the object, and feeding the sealed .glb back is refused.
	again := runPlaybounds(t, path, "-write-scene")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Object != playbounds.Object || strings.Count(string(raw), playbounds.Group) != 1 {
		t.Errorf("rerun object %q, scene:\n%s", again.Object, raw)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"playbounds", glb, "-glb", filepath.Join(dir, "twice.glb")}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("sealing a sealed .glb: exit %d, stderr %s", code, stderr.String())
	}
	// The same volumes come from the navigation mesh kiln navmesh wrote.
	nav := filepath.Join(dir, "nav.json")
	if code := cliassetgraph.Run([]string{"navmesh", path, "-agent-radius", "0.4", "-o", nav}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("navmesh: exit %d, stderr %s", code, stderr.String())
	}
	fromNav := runPlaybounds(t, path, "-navmesh", nav)
	if len(fromNav.Playbounds.Volumes) != 1 || math.Abs(fromNav.Playbounds.Volumes[0].Size[0]-pb.Volumes[0].Size[0]) > 1e-6 {
		t.Errorf("volumes from -navmesh %+v, want %+v", fromNav.Playbounds.Volumes, pb.Volumes)
	}
}

func TestPlayboundsCLIUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"level.glb", "-write-scene"},
		{"level.scene.yaml", "-glb", "out.gltf"},
		{"level.scene.yaml", "-o", "out.txt"},
		{"level.scene.yaml", "-jump-height", "0"},
		{"level.scene.yaml", "-max-slope", "90"},
		{"level.scene.yaml", "-start", "1,2"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"playbounds"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr %s", args, code, stderr.String())
		}
	}
}
