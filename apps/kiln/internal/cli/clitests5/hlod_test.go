package clitests5

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// writeHLODLevel writes a level of 40 crates and rocks in three materials over a 2x2 grid of 16 m cells, ten in each cell and every material in every cell, beside a dynamic crate and a hidden rock that must stay out of the proxies.
func writeHLODLevel(t *testing.T, dir string) string {
	t.Helper()
	mats := map[string]string{"wood": "#8b5a2b", "metal": "#7a8a99", "stone": "#777066"}
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, color := range mats {
		body := fmt.Sprintf("type: material\nversion: 1\nbaseColor: '%s'\nroughness: 0.8\n", color)
		if err := os.WriteFile(filepath.Join(dir, "materials", name+".material.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var b strings.Builder
	b.WriteString("version: 4\nname: HLOD level\nlayers:\n  - name: main\n    objects:\n")
	b.WriteString("      - id: cam\n        \"y\": 3\n        posZ: 40\n        camera:\n          fov: 60\n          current: true\n")
	b.WriteString("      - id: sun\n        \"y\": 10\n        rotX: -0.9\n        light:\n          kind: directional\n")
	n := 0
	for cz := range 2 {
		for cx := range 2 {
			for k := range 10 {
				x := float64(cx*16) + 2 + float64(k%5)*3
				z := float64(cz*16) + 4 + float64(k/5)*6
				switch {
				case k < 4:
					fmt.Fprintf(&b, "      - id: crate_%d\n        x: %g\n        \"y\": 0.5\n        posZ: %g\n        rotY: %g\n        mesh: box\n        material: materials/wood.material.yaml\n", n, x, z, 0.3*float64(k))
				case k < 7:
					fmt.Fprintf(&b, "      - id: crate_%d\n        x: %g\n        \"y\": 0.4\n        posZ: %g\n        scaleX: 0.8\n        scaleY: 0.8\n        scaleZ: 0.8\n        mesh: box\n        material: materials/metal.material.yaml\n", n, x, z)
				default:
					fmt.Fprintf(&b, "      - id: rock_%d\n        x: %g\n        \"y\": 0.6\n        posZ: %g\n        scaleX: 1.4\n        scaleY: 0.9\n        scaleZ: 1.1\n        mesh: sphere\n        material: materials/stone.material.yaml\n", n, x, z)
				}
				n++
			}
		}
	}
	b.WriteString("      - id: mover\n        x: 8\n        \"y\": 0.5\n        posZ: 8\n        mesh: box\n        material: materials/wood.material.yaml\n        components:\n          body3d:\n            kind: dynamic\n")
	b.WriteString("      - id: ghost\n        x: 24\n        \"y\": 0.5\n        posZ: 24\n        visible: false\n        mesh: sphere\n        material: materials/stone.material.yaml\n")
	path := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runHLOD(t *testing.T, args ...string) cliuv.HlodResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"hlod", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("hlod %v: exit %d\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
	}
	var res cliuv.HlodResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	return res
}

func TestHLODMerge(t *testing.T) {
	dir := t.TempDir()
	level := writeHLODLevel(t, dir)
	const maxTris = 300
	out := filepath.Join(dir, "hlod")
	res := runHLOD(t, level, "-cell", "16", "-tex-size", "128", "-max-tris", fmt.Sprint(maxTris), "-o", out, "-write-scene")

	if len(res.Cells) != 4 {
		t.Fatalf("%d proxies, want 4: %+v", len(res.Cells), res.Cells)
	}
	seen := map[string]bool{}
	for _, c := range res.Cells {
		if c.Level != 1 || len(c.SourceObjects) != 10 || c.SourceMaterials != 3 {
			t.Errorf("%s: level %d, %d objects in %d materials, want level 1 with 10 objects in 3", c.ID, c.Level, len(c.SourceObjects), c.SourceMaterials)
		}
		if c.Materials != 1 || c.Textures != 1 || c.TextureSize != 128 {
			t.Errorf("%s: %d materials, %d textures at %dpx, want one material and one 128px texture", c.ID, c.Materials, c.Textures, c.TextureSize)
		}
		if c.Triangles > maxTris || c.Triangles == 0 || c.SourceTriangles <= maxTris {
			t.Errorf("%s: %d -> %d triangles, want a cut to at most %d", c.ID, c.SourceTriangles, c.Triangles, maxTris)
		}
		if !(c.Begin > 0 && c.BeginMargin > 0) {
			t.Errorf("%s: begins at %v over %v", c.ID, c.Begin, c.BeginMargin)
		}
		for _, id := range c.SourceObjects {
			seen[id] = true
		}
		if _, err := os.Stat(c.File); err != nil {
			t.Errorf("%s: %v", c.ID, err)
		}
	}
	if len(seen) != 40 || seen["mover"] || seen["ghost"] {
		t.Errorf("proxies replace %d objects, want the 40 static, visible ones", len(seen))
	}
	reasons := map[string]string{}
	for _, s := range res.Skipped {
		reasons[s.Object] = s.Reason
	}
	if !strings.Contains(reasons["mover"], "dynamic") || reasons["ghost"] != "hidden" {
		t.Errorf("skipped %v, want mover as dynamic and ghost as hidden", reasons)
	}

	// The proxies load from the scene, each with its own model drawn with one material.
	sc, ds, err := sceneclothedit1.Load(level, scenecore2.LoadOptions{})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load rewritten scene: %v %v", err, ds)
	}
	var proxies []string
	for _, l := range sc.Doc.Layers {
		for _, o := range l.Objects {
			if slices.Contains(o.Groups, sceneperf.HLODGroup) {
				proxies = append(proxies, o.ID)
				if o.VisibilityRange == nil || o.VisibilityRange.Fade != sceneformat.VisibilityFadeDependencies || o.VisibilityRange.Begin <= 0 {
					t.Errorf("%s: visibility range %+v", o.ID, o.VisibilityRange)
				}
			} else if seen[o.ID] {
				if o.VisibilityRange == nil || o.VisibilityRange.Fade != sceneformat.VisibilityFadeDependencies || !strings.HasPrefix(o.VisibilityRange.Parent, "hlod1_") || o.VisibilityRange.End != 0 {
					t.Errorf("%s: visibility range %+v, want its proxy as parent", o.ID, o.VisibilityRange)
				}
			} else if o.VisibilityRange != nil {
				t.Errorf("%s keeps no HLOD but has visibility range %+v", o.ID, o.VisibilityRange)
			}
		}
	}
	if len(proxies) != 4 {
		t.Fatalf("scene has proxies %v, want 4", proxies)
	}

	// Near, the camera sees the props and not their proxies; far, the reverse.
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: 32, H: 32, MSAA: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	center := math3d.Vec3{X: 16, Z: 16}
	// The far camera zooms in so the level still covers pixels; visibility ranges go by distance alone.
	look := func(dist, fov float32) {
		t.Helper()
		cam := scene3d.NewPerspectiveCamera(center.Add(math3d.Vec3{Y: dist * 0.3, Z: dist}), fov*math.Pi/180, 1, 0.1, 5000)
		cam.LookAt(center, math3d.Vec3{Y: 1})
		if _, _, err := sess.Frame(cam); err != nil {
			t.Fatal(err)
		}
	}
	far := float32(0)
	for _, c := range res.Cells {
		far = max(far, float32(c.Begin+c.BeginMargin))
	}
	look(40, 60)
	for _, id := range proxies {
		if sess.Visible(id) {
			t.Errorf("near: proxy %s drawn", id)
		}
	}
	for _, id := range []string{"crate_0", "rock_39"} {
		if !sess.Visible(id) {
			t.Errorf("near: %s not drawn", id)
		}
	}
	look(far*1.6, 4)
	for _, id := range proxies {
		if !sess.Visible(id) {
			t.Errorf("far: proxy %s not drawn", id)
		}
	}
	for id := range seen {
		if sess.Visible(id) {
			t.Errorf("far: %s drawn beside its proxy", id)
		}
	}

	// A second run replaces the first one's proxies and ranges instead of adding to them, and writes the same proxies.
	before, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	glb, err := os.ReadFile(res.Cells[0].File)
	if err != nil {
		t.Fatal(err)
	}
	again := runHLOD(t, level, "-cell", "16", "-tex-size", "128", "-max-tris", fmt.Sprint(maxTris), "-o", out, "-write-scene")
	after, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("a second run changed the scene:\n%s\n---\n%s", before, after)
	}
	if len(again.Cells) != 4 {
		t.Errorf("second run: %d proxies", len(again.Cells))
	}
	glb2, err := os.ReadFile(again.Cells[0].File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(glb, glb2) {
		t.Error("the same level gave different proxy bytes")
	}
}

func TestHLODNoBudget(t *testing.T) {
	dir := t.TempDir()
	level := writeHLODLevel(t, dir)
	res := runHLOD(t, level, "-cell", "16", "-tex-size", "128", "-o", filepath.Join(dir, "hlod"))
	for _, c := range res.Cells {
		if c.Triangles != c.SourceTriangles || c.Materials != 1 || c.Textures != 1 {
			t.Errorf("%s: %d -> %d triangles in %d materials and %d textures, want every triangle kept in one material and texture", c.ID, c.SourceTriangles, c.Triangles, c.Materials, c.Textures)
		}
	}
	if raw, err := os.ReadFile(level); err != nil || bytes.Contains(raw, []byte(sceneperf.HLODGroup)) {
		t.Errorf("without -write-scene the scene changed: %v", err)
	}
}

func TestHLODLevel2(t *testing.T) {
	dir := t.TempDir()
	level := writeHLODLevel(t, dir)
	res := runHLOD(t, level, "-cell", "16", "-levels", "2", "-tex-size", "128", "-max-tris", "200", "-o", filepath.Join(dir, "hlod"), "-write-scene")
	if len(res.Cells) != 5 {
		t.Fatalf("%d proxies, want 4 of level 1 and 1 of level 2", len(res.Cells))
	}
	top := res.Cells[4]
	if top.Level != 2 || len(top.SourceObjects) != 4 || top.SourceMaterials != 4 || top.Materials != 1 || top.Triangles > 200 {
		t.Errorf("level 2 proxy %+v", top)
	}
	for _, c := range res.Cells[:4] {
		// End is the float32 sum the scene stores, so it matches the level 2 band to float32 precision.
		if top.Begin < c.Begin+c.BeginMargin || math.Abs(c.End-(top.Begin+top.BeginMargin)) > 1e-4*c.End {
			t.Errorf("%s draws from %v over %v to %v, level 2 from %v over %v", c.ID, c.Begin, c.BeginMargin, c.End, top.Begin, top.BeginMargin)
		}
	}
	sc, ds, err := sceneclothedit1.Load(level, scenecore2.LoadOptions{})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load rewritten scene: %v %v", err, ds)
	}
	for _, c := range res.Cells[:4] {
		if o := sceneobject.FindObjectDoc(sc.Doc, c.ID); o == nil || o.VisibilityRange == nil || o.VisibilityRange.Parent != top.ID {
			t.Errorf("%s does not name %s as its parent", c.ID, top.ID)
		}
	}
}

func TestHLODRemesh(t *testing.T) {
	dir := t.TempDir()
	level := writeHLODLevel(t, dir)
	res := runHLOD(t, level, "-cell", "32", "-mode", "remesh", "-tex-size", "256", "-max-tris", "400", "-o", filepath.Join(dir, "hlod"))
	if len(res.Cells) != 1 {
		t.Fatalf("%d proxies, want 1", len(res.Cells))
	}
	c := res.Cells[0]
	if len(c.SourceObjects) != 40 || c.Materials != 1 || c.Textures != 2 || c.Triangles > 400 || c.Triangles == 0 {
		t.Errorf("remesh proxy %+v", c)
	}
}

func TestHLODUsage(t *testing.T) {
	dir := t.TempDir()
	level := writeHLODLevel(t, dir)
	for _, args := range [][]string{
		{level, "-levels", "3"},
		{level, "-mode", "blend"},
		{level, "-tex-size", "100"},
		{level, "-screen", "1"},
		{level, "-cell", "0"},
		{level, "-write-scene", "-o", filepath.Join(t.TempDir(), "elsewhere")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"hlod"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("hlod %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
