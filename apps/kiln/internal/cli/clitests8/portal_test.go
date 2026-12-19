package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func TestPortalCLISceneYAMLAndOutputs(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "two_rooms.scene.yaml")
	// 2-room enclosed building:
	// Outer bounds [0,10] x [0,3.5] x [0,5], floor [0,0.5], ceiling [3.0,3.5],
	// partition wall at x=[4.5,5.5] with doorway at z=[1.5,3.5], y=[0.5,2.5].
	yaml := strings.Join([]string{
		"version: 4",
		"name: two_rooms",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: floor",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 0.25",
		"        posZ: 2.5",
		"        scaleX: 10",
		"        scaleY: 0.5",
		"        scaleZ: 5",
		"      - id: ceiling",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 3.25",
		"        posZ: 2.5",
		"        scaleX: 10",
		"        scaleY: 0.5",
		"        scaleZ: 5",
		"      - id: wall_west",
		"        mesh: box",
		"        x: 0.25",
		"        \"y\": 1.75",
		"        posZ: 2.5",
		"        scaleX: 0.5",
		"        scaleY: 2.5",
		"        scaleZ: 5",
		"      - id: wall_east",
		"        mesh: box",
		"        x: 9.75",
		"        \"y\": 1.75",
		"        posZ: 2.5",
		"        scaleX: 0.5",
		"        scaleY: 2.5",
		"        scaleZ: 5",
		"      - id: wall_north",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 1.75",
		"        posZ: 0.25",
		"        scaleX: 9",
		"        scaleY: 2.5",
		"        scaleZ: 0.5",
		"      - id: wall_south",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 1.75",
		"        posZ: 4.75",
		"        scaleX: 9",
		"        scaleY: 2.5",
		"        scaleZ: 0.5",
		"      - id: part_north",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 1.75",
		"        posZ: 1.0",
		"        scaleX: 1.0",
		"        scaleY: 2.5",
		"        scaleZ: 1.0",
		"      - id: part_south",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 1.75",
		"        posZ: 4.0",
		"        scaleX: 1.0",
		"        scaleY: 2.5",
		"        scaleZ: 1.0",
		"      - id: part_lintel",
		"        mesh: box",
		"        x: 5",
		"        \"y\": 2.75",
		"        posZ: 2.5",
		"        scaleX: 1.0",
		"        scaleY: 0.5",
		"        scaleZ: 2.0",
		"",
	}, "\n")
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	outJSON := filepath.Join(dir, "portals.json")
	occGLB := filepath.Join(dir, "occluder.glb")
	dbgGLB := filepath.Join(dir, "portals_debug.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"portal", scenePath,
		"-cell-size", "0.5",
		"-shrink", "0.05",
		"-min-portal-width", "0.6",
		"-max-portal-width", "4.0",
		"-o", outJSON,
		"-occluder", occGLB,
		"-debug-mesh", dbgGLB,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.PortalResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "portal" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Rooms != 2 || doc.Portals != 1 {
		t.Fatalf("Rooms=%d Portals=%d, want 2 and 1\nbounds=%+v rooms=%+v", doc.Rooms, doc.Portals, doc.Graph.Bounds, doc.Graph.Rooms)
	}
	if doc.OccluderStats.OccluderTriangles == 0 {
		t.Fatalf("expected non-zero occluder triangles")
	}

	// Verify portals.json parses back cleanly.
	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read portals.json: %v", err)
	}
	var pg scenelighting.PortalGraph
	if err := json.Unmarshal(raw, &pg); err != nil {
		t.Fatalf("unmarshal portals.json: %v", err)
	}
	if len(pg.Rooms) != 2 || len(pg.Portals) != 1 || len(pg.PVS) != 2 {
		t.Fatalf("unexpected portals.json contents: rooms=%d portals=%d pvs=%d", len(pg.Rooms), len(pg.Portals), len(pg.PVS))
	}
	if !pg.PVS[0][1] || !pg.PVS[1][0] {
		t.Fatalf("expected symmetric mutual visibility in portals.json PVS: %v", pg.PVS)
	}

	// Verify occluder.glb and portals_debug.glb load cleanly as GLBs.
	for _, p := range []string{occGLB, dbgGLB} {
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("%s missing or empty: err=%v", p, err)
		}
		sc, ds, _, err := clispatial.LoadModelFile(p, clicore.ModelVars{})
		if err != nil || len(sceneclothedit3.WorldMeshes(sc)) == 0 {
			t.Fatalf("loadModelFile(%s) failed: err=%v diags=%v", p, err, ds)
		}
	}

	// Also verify GLB input works end-to-end (export scene to GLB first, then run kiln portal on it).
	levelGLB := filepath.Join(dir, "level.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"export", scenePath, "-o", levelGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("export level.glb failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"portal", levelGLB, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("portal on GLB failed: exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var glbDoc clipose.PortalResult
	if err := json.Unmarshal(stdout.Bytes(), &glbDoc); err != nil {
		t.Fatalf("unmarshal glb stdout json: %v", err)
	}
	if !glbDoc.OK || glbDoc.Rooms != 2 || glbDoc.Portals != 1 {
		t.Fatalf("GLB run unexpected result: ok=%v rooms=%d portals=%d", glbDoc.OK, glbDoc.Rooms, glbDoc.Portals)
	}
}

func TestPortalCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"portal"},
		{"portal", "a.glb", "-cell-size", "0"},
		{"portal", "a.glb", "-shrink", "-0.1"},
		{"portal", "a.glb", "-min-portal-width", "3", "-max-portal-width", "1"},
		{"portal", "a.glb", "-occluder", "bad.obj"},
		{"portal", "a.glb", "-debug-mesh", "bad.obj"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
