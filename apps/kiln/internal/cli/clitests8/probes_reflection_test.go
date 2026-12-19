package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// writeTwoRoomsScene writes the walled two-room building of TestPortalCLISceneYAMLAndOutputs, lit so its probes see something.
func writeTwoRoomsScene(t *testing.T, dir string) string {
	t.Helper()
	box := func(id string, x, y, z, sx, sy, sz float64) string {
		return strings.Join([]string{
			"      - id: " + id,
			"        mesh: box",
			"        x: " + clitest2.Ftoa(x),
			"        \"y\": " + clitest2.Ftoa(y),
			"        posZ: " + clitest2.Ftoa(z),
			"        scaleX: " + clitest2.Ftoa(sx),
			"        scaleY: " + clitest2.Ftoa(sy),
			"        scaleZ: " + clitest2.Ftoa(sz),
		}, "\n")
	}
	yaml := strings.Join([]string{
		"version: 4",
		"name: two_rooms",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: lamp_a",
		"        x: 2.5",
		"        \"y\": 2",
		"        posZ: 2.5",
		"        light: {kind: point, color: '#ffd0a0', intensity: 8, range: 8}",
		"      - id: lamp_b",
		"        x: 7.5",
		"        \"y\": 2",
		"        posZ: 2.5",
		"        light: {kind: point, color: '#a0c0ff', intensity: 8, range: 8}",
		box("floor", 5, 0.25, 2.5, 10, 0.5, 5),
		box("ceiling", 5, 3.25, 2.5, 10, 0.5, 5),
		box("wall_west", 0.25, 1.75, 2.5, 0.5, 2.5, 5),
		box("wall_east", 9.75, 1.75, 2.5, 0.5, 2.5, 5),
		box("wall_north", 5, 1.75, 0.25, 9, 2.5, 0.5),
		box("wall_south", 5, 1.75, 4.75, 9, 2.5, 0.5),
		box("part_north", 5, 1.75, 1.0, 1.0, 2.5, 1.0),
		box("part_south", 5, 1.75, 4.0, 1.0, 2.5, 1.0),
		box("part_lintel", 5, 2.75, 2.5, 1.0, 0.5, 2.0),
		"",
	}, "\n")
	p := filepath.Join(dir, "two_rooms.scene.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProbesReflectionRoomsWriteScene(t *testing.T) {
	dir := t.TempDir()
	scenePath := writeTwoRoomsScene(t, dir)
	portals := filepath.Join(dir, "portals.json")
	if code, _, stderr := clitest2.RunWithProbeOpts(t, nil, "portal", scenePath, "-cell-size", "0.5", "-shrink", "0.05", "-min-portal-width", "0.6", "-max-portal-width", "4", "-o", portals); code != clicore.ExitOK {
		t.Fatalf("portal: exit %d: %s", code, stderr)
	}
	var graph scenelighting.PortalGraph
	raw, err := os.ReadFile(portals)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &graph); err != nil || len(graph.Rooms) != 2 {
		t.Fatalf("portal graph: %v, %d rooms", err, len(graph.Rooms))
	}

	outDir := filepath.Join(dir, "probes")
	args := []string{"probes", scenePath, "-reflection", "rooms", "-rooms-from", portals, "-size", "8", "-spacing", "2", "-samples", "16", "-o", outDir, "-write-scene", "-json"}
	code, stdout, stderr := clitest2.RunWithProbeOpts(t, nil, args...)
	if code != clicore.ExitOK {
		t.Fatalf("probes: exit %d: %s %s", code, stderr, stdout)
	}
	var rep climesh.ProbesResult
	clitest1.DecodeOne(t, stdout, &rep)
	if rep.Reflection != "rooms" || len(rep.ReflectionProbes) != 2 || rep.Scene != scenePath {
		t.Fatalf("report %+v", rep)
	}
	for i, p := range rep.ReflectionProbes {
		room := graph.Rooms[i]
		for a := range 3 {
			if !clitest2.Near(p.Bounds.Min[a], room.Bounds.Min[a], 1e-3) || !clitest2.Near(p.Bounds.Max[a], room.Bounds.Max[a], 1e-3) {
				t.Fatalf("probe %s box %+v, want room %d bounds %+v", p.ID, p.Bounds, room.ID, room.Bounds)
			}
		}
		if !p.BoxProjection {
			t.Fatalf("room probe %s without box projection", p.ID)
		}
		data, err := os.ReadFile(p.File)
		if err != nil {
			t.Fatal(err)
		}
		img, err := render3d.DecodeHDR(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Width != 6*8 || img.Height != 8 {
			t.Fatalf("%s is %dx%d, want a 48x8 strip of six 8px faces", p.File, img.Width, img.Height)
		}
	}

	firstScene, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatal(err)
	}
	firstCube, err := os.ReadFile(rep.ReflectionProbes[0].File)
	if err != nil {
		t.Fatal(err)
	}
	firstGrid, err := os.ReadFile(rep.LightProbeData)
	if err != nil {
		t.Fatal(err)
	}

	sc, ds, err := climesh.LoadProjectScene(scenePath, "", "")
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("NSGo Game load: %v %v", err, ds)
	}
	b := sc.Built
	if len(b.ReflectionProbes) != 2 || len(b.LightProbeGrids) != 1 {
		t.Fatalf("loaded %d reflection probes and %d grids", len(b.ReflectionProbes), len(b.LightProbeGrids))
	}
	for i, rp := range b.ReflectionProbes {
		if rp.Cubemap == nil || rp.Cubemap.Size != 8 || rp.Prefiltered == nil || len(rp.Prefiltered.Mips) != 3 {
			t.Fatalf("probe %s not baked as expected: %+v", rp.Object, rp.Prefiltered)
		}
		_, lo, hi := rp.WorldBounds()
		room := graph.Rooms[i].Bounds
		if !clitest2.Near(float64(lo.X), room.Min[0], 1e-3) || !clitest2.Near(float64(hi.Y), room.Max[1], 1e-3) || !clitest2.Near(float64(hi.Z), room.Max[2], 1e-3) {
			t.Fatalf("probe %s world box %v..%v, want %+v", rp.Object, lo, hi, room)
		}
	}
	if g := b.LightProbeGrids[0].Grid; g == nil || g.Counts != rep.Grid {
		t.Fatalf("light probe grid %+v, want counts %v", g, rep.Grid)
	}

	// A second run replaces what the first added, byte for byte.
	if code, _, stderr := clitest2.RunWithProbeOpts(t, nil, args...); code != clicore.ExitOK {
		t.Fatalf("rerun: exit %d: %s", code, stderr)
	}
	for _, c := range []struct {
		path string
		want []byte
	}{{scenePath, firstScene}, {rep.ReflectionProbes[0].File, firstCube}, {rep.LightProbeData, firstGrid}} {
		got, err := os.ReadFile(c.path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, c.want) {
			t.Fatalf("%s changed on a second run", c.path)
		}
	}
	doc, err := sceneformat.ParseWith(firstScene, sceneformat.ParseOptions{File: scenePath})
	if err != nil {
		t.Fatal(err)
	}
	tagged := 0
	for _, o := range doc.Layers[0].Objects {
		if slices.Contains(o.Groups, scenelighting.ProbesGroup) {
			tagged++
		}
	}
	if tagged != 3 {
		t.Fatalf("%d tagged objects, want 2 reflection probes and 1 grid", tagged)
	}
}

func TestProbesReflectionCellsKTX2(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "islands.scene.yaml")
	// Two islands 30m apart: the cells between them have nothing to reflect.
	yaml := "version: 4\nname: islands\nlayers:\n  - name: main\n    objects:\n" +
		"      - id: sun\n        light: {kind: directional, intensity: 2}\n        rotX: -1\n" +
		"      - id: west\n        mesh: box\n        \"y\": 1\n        scaleY: 2\n" +
		"      - id: east\n        mesh: box\n        x: 30\n        \"y\": 1\n        scaleY: 2\n"
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "probes")
	code, stdout, stderr := clitest2.RunWithProbeOpts(t, nil, "probes", scenePath, "-reflection", "auto", "-cell", "8", "-size", "8", "-format", "ktx2", "-spacing", "4", "-samples", "8", "-o", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr, stdout)
	}
	var rep climesh.ProbesResult
	clitest1.DecodeOne(t, stdout, &rep)
	if rep.Reflection != "cells" || len(rep.ReflectionProbes) != 2 || rep.Scene != "" {
		t.Fatalf("report %+v", rep)
	}
	for _, p := range rep.ReflectionProbes {
		if p.BoxProjection {
			t.Fatalf("cell probe %s box-projected without -box-projection", p.ID)
		}
		data, err := os.ReadFile(p.File)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(p.File, ".ktx2") {
			t.Fatalf("file %s", p.File)
		}
		h, levels, err := ktx2.DecodeHeader(data)
		if err != nil {
			t.Fatal(err)
		}
		if h.FaceCount != 6 || h.PixelWidth != 8 || len(levels) != 4 || ktx2.Validate(data) != nil {
			t.Fatalf("%s: header %+v with %d levels", p.File, h, len(levels))
		}
	}
	if raw, err := os.ReadFile(scenePath); err != nil || string(raw) != yaml {
		t.Fatalf("the scene changed without -write-scene: %v", err)
	}
}

func TestProbesReflectionUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest2.WriteProbesFixture(t, dir)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-write-scene", "-o", dir}, "needs -reflection"},
		{[]string{"-reflection", "spheres", "-o", dir}, "-reflection must be"},
		{[]string{"-reflection", "cells"}, "needs -o"},
		{[]string{"-reflection", "cells", "-format", "ktx2", "-write-scene", "-o", dir}, "needs -format hdr"},
		{[]string{"-reflection", "cells", "-size", "2048", "-o", dir}, "-size must be"},
		{[]string{"-reflection", "cells", "-rooms-from", "x.json", "-o", dir}, "-rooms-from places rooms"},
		{[]string{"-reflection", "cells", "-write-scene", "-size", "4", "-samples", "4", "-o", t.TempDir()}, "must be inside the scene's project directory"},
	} {
		code, _, stderr := clitest2.RunWithProbeOpts(t, nil, append([]string{"probes", scenePath}, c.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error containing %q", c.args, code, stderr, c.want)
		}
	}
}
