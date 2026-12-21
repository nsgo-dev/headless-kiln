package clitests3

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// sourceCharacter builds from a model and views already on disk, as a Hunyuan job's output and its concept art are.
const sourceCharacter = `version: 1
name: Tide Healer
height: 1.5
source:
  mesh: human.glb
  views: {front: front.png, back: back.png}
game:
  project: false
  look: pbr
  lods: [1, 0.5]
  expressions: [visemes]
  clips: [walk]
  export: [glb, usd]
`

// TestCharacterFromSource runs every local step on a model and views that are already on disk: it sends no request and reads no key, scales the model to the height before rigging, so the rig and the clips are in metres, writes the glb with a LOD chain whose coarser level carries no face shapes and a USD-ready glb, renders the review, and on a rerun redoes only the steps downstream of what changed.
func TestCharacterFromSource(t *testing.T) {
	r := clitest4.NewGenRig(t)
	human, err := filepath.Abs(clitest2.RigHuman)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if _, err := climesh.ConvertToGLB(human, "human.glb"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]color.RGBA{"front.png": {200, 60, 60, 255}, "back.png": {60, 60, 200, 255}} {
		if err := os.WriteFile(name, clitest1.GenPNG(t, c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(c string) {
		if err := os.WriteFile("healer.character.yaml", []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(sourceCharacter)
	args := []string{"character", "healer.character.yaml", "-size", "48x64", "-frames", "2", "-device", "cpu"}
	step := func(want string) clicore.CharacterResult {
		t.Helper()
		var doc clicore.CharacterResult
		if code := r.RunJSON(&doc, args...); code != clicore.ExitOK {
			t.Fatalf("exit %d: %+v", code, doc)
		}
		if got := clitest1.StepStates(doc); got != want {
			t.Errorf("steps %s, want %s", got, want)
		}
		return doc
	}
	doc := step("views=ran model=skipped mesh=ran rig=ran expressions=ran clips=ran export=ran scene=ran turntable=ran review=ran")
	// The test figure is flat-shaded, every triangle with vertices of its own, which the decimator keeps as seams, so its LOD level cannot shrink: that warning is the only one.
	for _, w := range doc.Warnings {
		if !strings.HasPrefix(w, "LOD 1 kept ") {
			t.Errorf("warning %q", w)
		}
	}
	const dir = "out/tide-healer"
	for _, f := range []string{"views/front.png", "views/back.png", "tide-healer-mesh.glb", "tide-healer-rigged.glb", "tide-healer-face.glb", "tide-healer-clips.glb", "export/tide-healer.glb", "export/tide-healer.glb.import.yaml", "export/tide-healer-usd.glb", "review/views.png", "review/face.png", "review/clips/walk/contact.png", "tide-healer.walk.cutscene.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	// The rig was fitted to the scaled mesh: the head ends near the character's height.
	var rig clitintmask.RigResult
	data, err := os.ReadFile(filepath.Join(dir, "tide-healer-rig.json"))
	if err != nil || json.Unmarshal(data, &rig) != nil {
		t.Fatalf("rig report: %v", err)
	}
	for _, b := range rig.Bones {
		if b.Name == "Head" && (b.Tail[1] < 1.2 || b.Tail[1] > 1.55) {
			t.Errorf("head ends at y %g, want near the 1.5 m height", b.Tail[1])
		}
	}
	var clips []clicore.CharacterClip
	if data, err := os.ReadFile(filepath.Join(dir, "tide-healer-clips.json")); err != nil || json.Unmarshal(data, &clips) != nil || len(clips) != 1 || clips[0].Name != "walk" || clips[0].Duration <= 0 || clips[0].Travel <= 0 {
		t.Errorf("clips file %+v: %v", clips, err)
	}
	// The turntable is antialiased by default.
	var turn struct{ SS, MSAA int }
	if data, err := os.ReadFile(filepath.Join(dir, "turntable", "manifest.json")); err != nil || json.Unmarshal(data, &turn) != nil || turn.SS != 2 || turn.MSAA != 4 {
		t.Errorf("turntable manifest %+v, want ss 2 and msaa 4: %v", turn, err)
	}
	if with, all := glbMorphMeshes(t, filepath.Join(dir, "export/tide-healer.glb")); with == 0 || with >= all {
		t.Errorf("%d of %d meshes carry morph targets; want the finest level only", with, all)
	}
	r.NoKey(".")
	if r.Count("") != 0 {
		t.Errorf("a source character sent %d requests", r.Count(""))
	}

	step("views=skipped model=skipped mesh=skipped rig=skipped expressions=skipped clips=skipped export=skipped scene=skipped turntable=skipped review=skipped")

	// Another clip redoes the clips and what is made from them, and keeps the mesh, the rig and the face.
	write(strings.Replace(sourceCharacter, "clips: [walk]", "clips: [walk, idle]", 1))
	step("views=skipped model=skipped mesh=skipped rig=skipped expressions=skipped clips=ran export=ran scene=ran turntable=ran review=ran")

	// A new back view redoes the views only, since nothing paints them.
	if err := os.WriteFile("back.png", clitest1.GenPNG(t, color.RGBA{10, 200, 10, 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	step("views=ran model=skipped mesh=skipped rig=skipped expressions=skipped clips=skipped export=skipped scene=skipped turntable=skipped review=skipped")
}

// glbMorphMeshes counts a .glb's meshes with morph targets and all its meshes.
func glbMorphMeshes(t *testing.T, path string) (with, all int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Targets []map[string]int `json:"targets"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	for _, m := range doc.Meshes {
		if len(m.Primitives) > 0 && len(m.Primitives[0].Targets) > 0 {
			with++
		}
	}
	return with, len(doc.Meshes)
}

// TestUSDIssues names what in a .glb Apple's USDZ converter cannot take.
func TestUSDIssues(t *testing.T) {
	glb := func(js string) string {
		t.Helper()
		body := []byte(js)
		for len(body)%4 != 0 {
			body = append(body, ' ')
		}
		out := make([]byte, 20, 20+len(body))
		binary.LittleEndian.PutUint32(out[0:4], 0x46546C67)
		binary.LittleEndian.PutUint32(out[4:8], 2)
		binary.LittleEndian.PutUint32(out[8:12], uint32(20+len(body)))
		binary.LittleEndian.PutUint32(out[12:16], uint32(len(body)))
		binary.LittleEndian.PutUint32(out[16:20], 0x4E4F534A)
		path := filepath.Join(t.TempDir(), "m.glb")
		if err := os.WriteFile(path, append(out, body...), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	issues, err := clicore.UsdIssues(glb(`{"asset":{"version":"2.0"},"images":[{"mimeType":"image/png"}],"meshes":[{"name":"body","primitives":[{"attributes":{"POSITION":0,"JOINTS_0":1}}]}]}`))
	if err != nil || len(issues) != 0 {
		t.Errorf("a plain glb: %v %v", issues, err)
	}
	issues, err = clicore.UsdIssues(glb(`{"asset":{"version":"2.0"},"extensionsUsed":["KHR_draco_mesh_compression","EXT_texture_webp"],"extensionsRequired":["KHR_draco_mesh_compression"],"images":[{"mimeType":"image/webp"}],"meshes":[{"name":"body","primitives":[{"mode":1,"attributes":{"POSITION":0,"JOINTS_1":2}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(issues, "; ")
	for _, want := range []string{"requires KHR_draco_mesh_compression", "uses EXT_texture_webp", "image 0 is image/webp", "more than four joints"} {
		if !strings.Contains(got, want) {
			t.Errorf("issues %q lack %q", got, want)
		}
	}
	if _, err := clicore.UsdIssues(glb("{")); err == nil {
		t.Error("a broken JSON chunk is not an error")
	}
}

// TestMeshLODShapesNeedsLODs refuses -lod-shapes without a LOD chain to apply it to.
func TestMeshLODShapesNeedsLODs(t *testing.T) {
	r := clitest4.NewGenRig(t)
	if code, _, stderr := r.Run("mesh", filepath.Join("testdata", "assets-tiny.glb"), "-lod-shapes", "1"); code != clicore.ExitUsage || !strings.Contains(stderr, "-lod-shapes needs -lods") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestCharacterDefaultGame runs the default game settings, a toon look, hair and skirt chains, every clip and every export, through the export step on a clothed figure: the deliverables carry the toon materials and the springs, the clips key the chains' swing, the .vrm names the character's author, and the export step's note gives the LOD chain's triangle counts and the files' sizes.
func TestCharacterDefaultGame(t *testing.T) {
	r := clitest4.NewGenRig(t)
	clothed, err := filepath.Abs(filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if _, err := climesh.ConvertToGLB(clothed, "clothed.glb"); err != nil {
		t.Fatal(err)
	}
	// The front view is the figure's own render, which kiln project registers to its silhouette.
	if code, st, stderr := clitest1.RunCapture(t, "render", "clothed.glb", "-o", "front.png", "-size", "128x256", "-device", "cpu", "-json"); code != clicore.ExitOK {
		t.Fatalf("render: exit %d\n%s\n%s", code, st, stderr)
	}
	yaml := "version: 1\nname: Tide Healer\nheight: 1.5\nsource:\n  mesh: clothed.glb\n  views: {front: front.png}\ngame:\n  authors: [Mira]\n"
	if err := os.WriteFile("healer.character.yaml", []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc clicore.CharacterResult
	if code := r.RunJSON(&doc, "character", "healer.character.yaml", "-until", "export", "-device", "cpu"); code != clicore.ExitOK {
		t.Fatalf("exit %d: %+v", code, doc)
	}
	if got, want := clitest1.StepStates(doc), "views=ran model=skipped mesh=ran texture=ran toon=ran rig=ran expressions=ran clips=ran export=ran"; got != want {
		t.Errorf("steps %s, want %s", got, want)
	}
	for _, w := range doc.Warnings {
		if !strings.HasPrefix(w, "LOD ") {
			t.Errorf("warning %q", w)
		}
	}
	for _, st := range doc.Steps {
		switch st.Name {
		case clicore.StepClips:
			if !strings.Contains(st.Note, "spring chains baked") {
				t.Errorf("clips note %q says nothing of the springs", st.Note)
			}
		case clicore.StepExport:
			if !strings.Contains(st.Note, "LOD triangles ") || !strings.Contains(st.Note, "tide-healer.glb ") || !strings.Contains(st.Note, "tide-healer.vrm ") {
				t.Errorf("export note %q lacks the LOD counts or sizes", st.Note)
			}
		}
	}
	const dir = "out/tide-healer/export/"
	for _, f := range []string{"tide-healer.glb", "tide-healer-usd.glb", "tide-healer.vrm"} {
		d := clitest3.GlbDocJSON(t, dir+f)
		ext, _ := d["extensions"].(map[string]any)
		if ext["VRMC_springBone"] == nil {
			t.Errorf("%s carries no springs", f)
		}
		used, _ := json.Marshal(d["extensionsUsed"])
		if !strings.Contains(string(used), "VRMC_materials_mtoon") {
			t.Errorf("%s carries no toon materials: %s", f, used)
		}
	}
	if meta := clitest3.GlbDocJSON(t, dir+"tide-healer.vrm")["extensions"].(map[string]any)["VRMC_vrm"].(map[string]any)["meta"].(map[string]any); meta["name"] != "Tide Healer" || fmt.Sprint(meta["authors"]) != "[Mira]" {
		t.Errorf("vrm meta %v", meta)
	}
	anims, _ := clitest3.GlbDocJSON(t, dir+"tide-healer.glb")["animations"].([]any)
	if len(anims) != len(gen.DefaultGameClips) {
		t.Errorf("%d clips in the export, want %d", len(anims), len(gen.DefaultGameClips))
	}
}

// TestCharacterVRMArgs names the character and every author of game.authors in the .vrm's meta, which kiln vrm requires, and says why no .vrm is written without them.
func TestCharacterVRMArgs(t *testing.T) {
	c := characterForTest(t, "version: 1\nname: Tide Healer\ndescription: a healer\ngame: {authors: [Mira, Studio Tide]}\n")
	p := &cliassetgraph.CharacterRun{A: &cliassemble2.App{}, C: c}
	args, why := p.VrmArgs("in.glb", "out.vrm")
	if got := strings.Join(args, " "); got != "vrm in.glb -o out.vrm -name Tide Healer -author Mira -author Studio Tide" || why != "" {
		t.Errorf("args %q (%s)", got, why)
	}
	c.Game.Authors = nil
	if args, why := p.VrmArgs("in.glb", "out.vrm"); args != nil || !strings.Contains(why, "game.authors") {
		t.Errorf("no authors: %v %q", args, why)
	}
}

// TestCharacterToonFlatKeep keeps the projected views' painting on every surface the character shows and delights only what the parts rebuild, unless game.toonFlat says otherwise.
func TestCharacterToonFlatKeep(t *testing.T) {
	half := 0.5
	allParts := gen.CharacterParts{Body: &gen.CharacterBody{}, Face: &gen.CharacterFace{}, Hair: []gen.CharacterHair{{From: "mesh"}}, ClothFrom: sceneobject.ClothFromMesh}
	modelSurface := allParts
	modelSurface.ClothFrom, modelSurface.Surface = "", gen.SurfaceModel
	for _, tc := range []struct {
		name      string
		c         gen.Character
		projected bool
		want      string
	}{
		{"projected model", gen.Character{}, true, "-toon-flat 0"},
		{"generator's own texture", gen.Character{}, false, ""},
		{"all parts", gen.Character{Parts: allParts}, true, ""},
		{"body only", gen.Character{Parts: gen.CharacterParts{Body: &gen.CharacterBody{}}}, true, "-toon-flat-keep cloth,face,hair"},
		{"library outfit", gen.Character{Parts: gen.CharacterParts{Body: &gen.CharacterBody{}, Face: &gen.CharacterFace{}, Outfit: []string{"blouse"}}}, true, "-toon-flat-keep hair"},
		{"outfit keeping the model's clothing", gen.Character{Parts: gen.CharacterParts{Body: &gen.CharacterBody{}, Outfit: []string{"blouse", scenegarments.PieceGenerated}}}, true, "-toon-flat-keep cloth,face,hair"},
		{"model surface", gen.Character{Parts: modelSurface}, true, "-toon-flat 0"},
		{"explicit share", gen.Character{Parts: modelSurface, Game: gen.CharacterGame{ToonFlat: &half}}, true, "-toon-flat 0.5"},
	} {
		p := &cliassetgraph.CharacterRun{C: &tc.c, Projected: tc.projected}
		if got, want := strings.Join(p.ToonArgs("in.glb", "out.glb"), " "), strings.TrimSpace("mesh in.glb -o out.glb -toon "+tc.want); got != want {
			t.Errorf("%s: toon step %q, want %q", tc.name, got, want)
		}
	}
}

// characterForTest parses a character file.
func characterForTest(t *testing.T, src string) *gen.Character {
	t.Helper()
	c, ds := gen.ParseCharacter(filepath.Join(t.TempDir(), "c.character.yaml"), []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	return c
}

// TestMeshNormalizeHeightExcludesSize refuses scaling a model by its height and by its largest extent at once.
func TestMeshNormalizeHeightExcludesSize(t *testing.T) {
	r := clitest4.NewGenRig(t)
	if code, _, stderr := r.Run("mesh", filepath.Join("testdata", "assets-tiny.glb"), "-normalize-height", "1.5", "-normalize-size", "2"); code != clicore.ExitUsage || !strings.Contains(stderr, "-normalize-height cannot be used with -normalize-size") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestCharacterAnimeChibiEndToEnd builds a chibi character using parts.body.template: anime-chibi,
// verifying face fitting, rigging, expression generation, rigcheck -humanoid -strict, and check -pbr-ranges.
func TestCharacterAnimeChibiEndToEnd(t *testing.T) {
	r := clitest4.NewGenRig(t)
	t.Chdir(t.TempDir())
	chibiPath := clitest4.ChibiRigSource(t, ".", true)
	if code, st, stderr := clitest1.RunCapture(t, "render", chibiPath, "-o", "front.png", "-size", "128x256", "-device", "cpu", "-json"); code != clicore.ExitOK {
		t.Fatalf("render front view: exit %d\n%s\n%s", code, st, stderr)
	}
	if code, st, stderr := clitest1.RunCapture(t, "render", chibiPath, "-o", "back.png", "-view", "back", "-size", "128x256", "-device", "cpu", "-json"); code != clicore.ExitOK {
		t.Fatalf("render back view: exit %d\n%s\n%s", code, st, stderr)
	}
	spec := `version: 1
name: Chibi Hero
height: 1.0
source:
  mesh: chibi.glb
  views: {front: front.png, back: back.png}
parts:
  body:
    template: anime-chibi
game:
  project: false
  look: pbr
  lods: [1]
  expressions: [visemes]
  clips: [idle]
  export: [glb]
`
	if err := os.WriteFile("chibi.character.yaml", []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	var doc clicore.CharacterResult
	if code := r.RunJSON(&doc, "character", "chibi.character.yaml", "-until", "export", "-device", "cpu"); code != clicore.ExitOK {
		t.Fatalf("character build exit %d: %+v", code, doc)
	}
	if got, want := clitest1.StepStates(doc), "views=ran model=skipped mesh=ran rig=ran expressions=ran clips=ran export=ran"; got != want {
		t.Errorf("steps = %s, want %s", got, want)
	}
	outGLB := filepath.Join("out", "chibi-hero", "export", "chibi-hero.glb")
	if with, _ := glbMorphMeshes(t, outGLB); with == 0 {
		t.Errorf("chibi export %s has no facial morph targets", outGLB)
	}
	if code, st, stderr := clitest1.RunCapture(t, "rigcheck", outGLB, "-humanoid", "-strict", "-json"); code != clicore.ExitOK {
		t.Fatalf("rigcheck -humanoid -strict on chibi export: exit %d\n%s\n%s", code, st, stderr)
	}
	if code, st, stderr := clitest1.RunCapture(t, "check", outGLB, "-pbr-ranges", "-json"); code != clicore.ExitOK {
		t.Fatalf("check -pbr-ranges on chibi export: exit %d\n%s\n%s", code, st, stderr)
	}
}
