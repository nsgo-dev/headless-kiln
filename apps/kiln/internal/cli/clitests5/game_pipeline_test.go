package clitests5

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestInitAndMultiClipExportCLI(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "hero")
	propDir := filepath.Join(dir, "prop")
	sceneDir := filepath.Join(dir, "diorama")

	// 1. Scaffold character, prop, and scene templates.
	code, stChar, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("init character: exit %d, stderr=%s", code, stderr)
	}
	var ir clirestored.InitResult
	clitest1.DecodeOne(t, stChar, &ir)
	if ir.Template != "character" || len(ir.Anims) != 2 {
		t.Fatalf("init character result unexpected: %+v", ir)
	}

	// Refuse overwrite without -force; allow with -force.
	if code, _, _ := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitFailed {
		t.Errorf("init without -force on existing dir: want exit %d, got %d", clicore.ExitFailed, code)
	}
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", "-force", charDir); code != clicore.ExitOK {
		t.Errorf("init -force failed: exit %d, stderr=%s", code, stderr)
	}

	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "prop", propDir); code != clicore.ExitOK {
		t.Fatalf("init prop: exit %d, stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "scene", sceneDir); code != clicore.ExitOK {
		t.Fatalf("init scene: exit %d, stderr=%s", code, stderr)
	}

	// 2. Every generated template passes kiln check cleanly (including game budget & loop checks!).
	charScene := filepath.Join(charDir, "character.scene.yaml")
	idleAnim := filepath.Join(charDir, "idle.cutscene.yaml")
	walkAnim := filepath.Join(charDir, "walk.cutscene.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "check", charScene, "-anim", idleAnim, "-loop", "-budget", "mobile", "-require-grounded", "-require-watertight"); code != clicore.ExitOK {
		t.Fatalf("character idle check failed: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", charScene, "-anim", walkAnim, "-loop", "-budget", "mobile"); code != clicore.ExitOK {
		t.Fatalf("character walk check failed: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", filepath.Join(propDir, "prop.scene.yaml"), "-budget", "mobile", "-require-grounded", "-require-watertight"); code != clicore.ExitOK {
		t.Fatalf("prop check failed: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", filepath.Join(sceneDir, "scene.scene.yaml"), "-budget", "mobile"); code != clicore.ExitOK {
		t.Fatalf("scene diorama check failed: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}

	// 3. Multi-clip GLB export: pack idle and walk into one character.glb.
	glbOut := filepath.Join(dir, "hero.glb")
	code, stExp, stderr := clitest1.RunCapture(t, "export", charScene,
		"-anim", "idle="+idleAnim,
		"-anim", "walk="+walkAnim,
		"-fps", "24", "-o", glbOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("multi-clip export: exit %d, stderr=%s", code, stderr)
	}
	var er clibakemaps.ExportResult
	clitest1.DecodeOne(t, stExp, &er)
	if er.Animations != 2 || len(er.AnimationNames) != 2 || er.AnimationNames[0] != "idle" || er.AnimationNames[1] != "walk" {
		t.Fatalf("export animation metadata wrong: %+v", er)
	}
	gdoc, err := gltf.LoadFS(os.DirFS(filepath.Dir(glbOut)), filepath.Base(glbOut))
	if err != nil {
		t.Fatalf("gltf.LoadFS(%s): %v", glbOut, err)
	}
	if len(gdoc.Animations) != 2 || gdoc.Animations[0].Name != "idle" || gdoc.Animations[1].Name != "walk" {
		t.Fatalf("decoded GLB animations wrong: %+v", gdoc.Animations)
	}

	// Validation: duplicate clip names and multiple -anim with -t or .obj fail with ExitUsage.
	if code, _, _ := clitest1.RunCapture(t, "export", charScene, "-anim", "same="+idleAnim, "-anim", "same="+walkAnim, "-o", filepath.Join(dir, "dup.glb")); code != clicore.ExitUsage {
		t.Errorf("duplicate anim name: want exit %d, got %d", clicore.ExitUsage, code)
	}
	if code, _, _ := clitest1.RunCapture(t, "export", charScene, "-anim", "a="+idleAnim, "-anim", "b="+walkAnim, "-t", "0.2", "-o", filepath.Join(dir, "badt.glb")); code != clicore.ExitUsage {
		t.Errorf("multi-anim with -t: want exit %d, got %d", clicore.ExitUsage, code)
	}
	if code, _, _ := clitest1.RunCapture(t, "export", charScene, "-anim", "a="+idleAnim, "-anim", "b="+walkAnim, "-o", filepath.Join(dir, "bad.obj")); code != clicore.ExitUsage {
		t.Errorf("multi-anim with .obj: want exit %d, got %d", clicore.ExitUsage, code)
	}
}

func TestLODChainBudgetRootMotionAndSpriteCLI(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "hero")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init character: exit %d, stderr=%s", code, stderr)
	}
	charScene := filepath.Join(charDir, "character.scene.yaml")
	walkAnim := filepath.Join(charDir, "walk.cutscene.yaml")

	// 1. One-click LOD chain via kiln mesh -subdivide 1 -lods 1.0,0.5,0.25.
	lodDir := filepath.Join(dir, "hero-lods")
	code, stLOD, stderr := clitest1.RunCapture(t, "mesh", charScene, "-only", "chest", "-subdivide", "1", "-lods", "1.0,0.5,0.25", "-o", lodDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mesh -lods: exit %d, stderr=%s", code, stderr)
	}
	var mr climesh.MeshResult
	clitest1.DecodeOne(t, stLOD, &mr)
	if len(mr.LODs) != 3 || mr.ImportSidecar == "" {
		t.Fatalf("expected 3 LOD levels and an import sidecar: %+v", mr)
	}
	if mr.LODs[0].Triangles <= mr.LODs[1].Triangles || mr.LODs[1].Triangles < mr.LODs[2].Triangles || mr.LODs[2].Triangles == 0 {
		t.Errorf("unexpected LOD triangle progression: %+v", mr.LODs)
	}
	for _, lv := range mr.LODs {
		if _, err := os.Stat(lv.File); err != nil {
			t.Errorf("missing LOD file %q: %v", lv.File, err)
		}
	}
	if _, err := os.Stat(mr.ImportSidecar); err != nil {
		t.Errorf("missing import sidecar %q: %v", mr.ImportSidecar, err)
	}

	// 2. Budget failure checks: -max-tris, -require-grounded, -require-watertight.
	code, stB1, _ := clitest1.RunCapture(t, "check", charScene, "-max-tris", "4", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("expected budget-exceeded failure, got exit %d", code)
	}
	var bDoc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stB1, &bDoc)
	hasCode := func(ds []diag.Diagnostic, want string) bool {
		for _, d := range ds {
			if d.Code == want {
				return true
			}
		}
		return false
	}
	if !hasCode(bDoc.Diagnostics, diag.CodeBudgetExceeded) {
		t.Errorf("expected %s diagnostic, got %+v", diag.CodeBudgetExceeded, bDoc.Diagnostics)
	}

	floatingPlane := filepath.Join(dir, "open.scene.yaml")
	if err := os.WriteFile(floatingPlane, []byte(`version: 4
name: Open
layers:
  - name: main
    objects:
      - id: cam
        "y": 2
        posZ: 4
        rotX: -0.4
        camera:
          fov: 45
          current: true
      - id: sun
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: sheet
        "y": 0.5
        mesh: plane
`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stB2, _ := clitest1.RunCapture(t, "check", floatingPlane, "-require-grounded", "-require-watertight", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("expected grounded+watertight failure, got exit %d", code)
	}
	var bDoc2 cliassemble3.CheckResult
	clitest1.DecodeOne(t, stB2, &bDoc2)
	if !hasCode(bDoc2.Diagnostics, diag.CodeAssetNotGrounded) || !hasCode(bDoc2.Diagnostics, diag.CodeAssetNotWatertight) {
		t.Errorf("expected grounded + watertight diagnostics, got %+v", bDoc2.Diagnostics)
	}

	// 3. Root motion & loop-gap metrics in inspect -anim -track.
	code, stInsp, stderr := clitest1.RunCapture(t, "inspect", charScene, "-anim", walkAnim, "-loop", "-track", "leg_l", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect trackStats: exit %d, stderr=%s", code, stderr)
	}
	var iDoc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stInsp, &iDoc)
	ts, ok := iDoc.TrackStats["leg_l"]
	if !ok || ts.TotalDistance <= 0 {
		t.Fatalf("expected non-zero trackStats for leg_l, got %+v", iDoc.TrackStats)
	}
	if math.Abs(ts.LoopGap) > 0.25 {
		t.Errorf("expected small loopGap for looping walk leg, got %g", ts.LoopGap)
	}

	// 4. Multi-direction spritesheet + JSON atlas via kiln sprite.
	spriteOut := filepath.Join(dir, "hero-walk.png")
	code, stSpr, stderr := clitest1.RunCapture(t, "sprite", charScene, "-anim", walkAnim, "-fps", "4", "-loop", "-dirs", "4", "-size", "24x24", "-atlas-format", "kiln", "-o", spriteOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sprite: exit %d, stderr=%s", code, stderr)
	}
	var sDoc clidraw.SpriteResult
	clitest1.DecodeOne(t, stSpr, &sDoc)
	if sDoc.Width != 96 || sDoc.Height != 96 || sDoc.Directions != 4 || sDoc.FramesPerDir != 4 {
		t.Fatalf("sprite sheet dimensions unexpected: %+v", sDoc)
	}
	sprImg := clitest2.DecodePNGFile(t, spriteOut)
	if sprImg.Bounds().Dx() != 96 || sprImg.Bounds().Dy() != 96 {
		t.Fatalf("decoded sprite PNG size=%v, want 96x96", sprImg.Bounds())
	}
	// Transparent corner + opaque character pixels inside cell.
	if sprImg.RGBAAt(0, 0).A != 0 {
		t.Errorf("expected transparent background corner (0,0) alpha 0, got %d", sprImg.RGBAAt(0, 0).A)
	}
	opaque := 0
	for y := range 24 {
		for x := range 24 {
			if sprImg.RGBAAt(x, y).A > 0 {
				opaque++
			}
		}
	}
	if opaque == 0 {
		t.Errorf("first sprite cell has zero opaque pixels")
	}
	atlasRaw, err := os.ReadFile(sDoc.Atlas)
	if err != nil {
		t.Fatalf("read atlas %q: %v", sDoc.Atlas, err)
	}
	var atlas clidraw.SpriteAtlas
	if err := json.Unmarshal(atlasRaw, &atlas); err != nil {
		t.Fatalf("decode atlas JSON: %v", err)
	}
	if len(atlas.Frames) != 16 || atlas.Frames[0].Direction != "S" || atlas.Frames[12].Direction != "E" {
		t.Fatalf("atlas frames unexpected: len=%d first=%+v", len(atlas.Frames), atlas.Frames[0])
	}
	if len(atlas.Frames[0].Trim) != 4 || atlas.Frames[0].Trim[2] <= 0 || atlas.Frames[0].Trim[3] <= 0 {
		t.Errorf("expected non-empty trim box in atlas frame 0, got %+v", atlas.Frames[0].Trim)
	}
}

// TestInitAssemblyPipeline scaffolds the assembly template, assembles it into a .glb and a scene, and checks the scene.
func TestInitAssemblyPipeline(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunApp(t, nil, "init", dir, "-template", "assembly", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln init -template assembly: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clirestored.InitResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Assembly != filepath.Join(dir, "robot.assembly.yaml") || len(doc.Files) != 3 {
		t.Fatalf("init result: %+v", doc)
	}
	sceneFile := filepath.Join(dir, "robot.scene.yaml")
	if code, stdout, stderr := clitest1.RunApp(t, nil, "assemble", doc.Assembly, "-o", filepath.Join(dir, "robot.glb"), "-scene", sceneFile, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln assemble: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunApp(t, nil, "check", sceneFile, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln check of the assembled scene: exit %d\n%s\n%s", code, stdout, stderr)
	}
}

// TestInitSkinnedPipeline scaffolds the skinned template, builds its boned sculpt into the model the scene loads, and checks and renders the walk cutscene that poses the model's joints, with no finding.
func TestInitSkinnedPipeline(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunApp(t, nil, "init", dir, "-template", "skinned", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln init -template skinned: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc clirestored.InitResult
	clitest1.DecodeOne(t, stdout, &doc)
	walk := filepath.Join(dir, "walk.cutscene.yaml")
	if doc.Sculpt != filepath.Join(dir, "rig.sculpt.yaml") || doc.Scene != filepath.Join(dir, "skinned.scene.yaml") || len(doc.Anims) != 1 || doc.Anims[0] != walk {
		t.Fatalf("init result: %+v", doc)
	}
	if code, stdout, stderr := clitest1.RunApp(t, nil, "sculpt", doc.Sculpt, "-o", filepath.Join(dir, "rig.glb"), "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = clitest1.RunApp(t, nil, "check", doc.Scene, "-anim", walk, "-json")
	var res cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitOK || len(res.Diagnostics) != 0 {
		t.Fatalf("kiln check -anim: exit %d, diagnostics %+v\n%s", code, res.Diagnostics, stderr)
	}
	if code, stdout, stderr := clitest1.RunApp(t, nil, "render", doc.Scene, "-anim", walk, "-t", "0.25", "-size", "64x36", "-o", filepath.Join(dir, "walk.png"), "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln render -anim: exit %d\n%s\n%s", code, stdout, stderr)
	}
}
