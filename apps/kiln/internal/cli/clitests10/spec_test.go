package clitests10

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb/glbrules"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/portrait"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/sewing"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/templatewrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec/formspectest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/cuekit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/abilityart"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cardface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/loottable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/movelist"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/palettecheck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape/shapespec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritestates"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/strokes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink/assetlinktest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/soundscape/soundscaperules"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/physprop/physjoints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterrainfoliage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texgen/l/texl"
	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/jsonschema"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"go.yaml.in/yaml/v3"
)

// specTokenBudget is the most tokens (characters / 4) kiln spec may print for one of kiln's own formats, so an agent can learn a format in one cheap call.
const specTokenBudget = 1500

// specExampleTokens raises the budget of a format whose example has to show more than its keys do: sculpt's shows surface detail, a sharp crease, separate shells and a colour seam, and its key list names every surface a material can have, since agents copy the first example they see more closely than any rule, and the stops of a gradient, the lamp of a glow, the thread of a stitch, the lobes of a body, its ribs and their joints, the ornament of a band, the parts of an eye and fur are sections of their own, and a cover of crystals is a shape of its own. cad's finishes the edges of the model, and its key list has the curved paths of a sweep, the ways the copies of a pattern differ and what a cover and a heap are made of, and how its parts are held together, made by hand and hung as cloth.
var specExampleTokens = map[string]int{"sculpt": 990, "cad": 560}

// kilnFormats are the formats kiln describes itself, with their file suffix and parser.
var kilnFormats = []struct {
	name, suffix string
	parse        func(file string, data []byte) []diag.Diagnostic
}{
	{"cad", ".cad.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := cadcore.Parse(f, d); return ds }},
	{"sculpt", ".sculpt.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseSculpt(f, d); return ds }},
	{"assembly", ".assembly.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneassembly.ParseAssembly(f, d); return ds }},
	{"reference", ".reference.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneparams.ParseReference(f, d); return ds }},
	{"texture", ".texture.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := sceneassembly.ParseTexture(f, d); return ds }},
	{"character", ".character.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := gen.ParseCharacter(f, d); return ds }},
	{"batch", ".batch.yaml", func(f string, d []byte) []diag.Diagnostic {
		if _, _, err := clidraw.ParseBatchManifest(d); err != nil {
			return []diag.Diagnostic{{Severity: diag.Error, File: f, Message: err.Error()}}
		}
		return nil
	}},
	{"pattern", ".pattern.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := sewing.Parse(d)
		return errDiag(f, err)
	}},
	{"strokes", ".strokes.yaml", func(f string, d []byte) []diag.Diagnostic { _, ds := strokes.Parse(f, d); return ds }},
	{"localize", ".localize.yaml", func(f string, d []byte) []diag.Diagnostic { _, err := localize.ParseRecipe(d); return errDiag(f, err) }},
	{"scatter", ".rules.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenewaterbody.ParseScatterRules(d)
		return errDiag(f, err)
	}},
	{"soundscape", ".rules.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := soundscaperules.ParseRules(d)
		return errDiag(f, err)
	}},
	{"curve", ".curve.yaml", func(f string, d []byte) []diag.Diagnostic {
		spec, err := scenescatter.ParseCurveSpec(d)
		if err == nil {
			_, err = scenescatter.NormalizeCurveSpec(spec)
		}
		return errDiag(f, err)
	}},
	{"skin", ".skin.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenelod.ParseSkinMeshSpec(d)
		return errDiag(f, err)
	}},
	{"kitbash", ".kitbash.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenevertex.ParseKitbashSpec(d)
		return errDiag(f, err)
	}},
	{"trim", ".trim.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenevetclinic.ParseTrimSheetSpec(d)
		return errDiag(f, err)
	}},
	{"pose", ".pose.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenelod.UnmarshalPoseYAML(d)
		return errDiag(f, err)
	}},
	{"ragdoll", ".ragdoll.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := clicore.ParseRagdollRig(d)
		return errDiag(f, err)
	}},
	{"lattice", ".lattice.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenemesh.ParseLatticeYAML(d)
		return errDiag(f, err)
	}},
	{"landmarks", ".landmarks.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := templatewrap.ParseLandmarks(d)
		return errDiag(f, err)
	}},
	{"hooks", ".hooks.yaml", func(f string, d []byte) []diag.Diagnostic {
		hooks, err := sceneclothproxy.ParseHooksYAML(d)
		for _, h := range hooks {
			if err == nil {
				err = sceneclothproxy.ValidateHookSpec(h)
			}
		}
		return errDiag(f, err)
	}},
	{"rigidbody", ".bodies.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := sceneboids.ParseRigidBodySpec(d)
		return errDiag(f, err)
	}},
	{"joints", ".joints.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := physjoints.ParseJointsFile(d)
		return errDiag(f, err)
	}},
	{"soundmap", ".soundmap.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animconstraints.ParseSoundMapYAML(d)
		return errDiag(f, err)
	}},
	{"tween", ".tween.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animbvh.ParseTweenSpec(d)
		return errDiag(f, err)
	}},
	{"rbf", ".rbf.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animconstraints.ParseRBFYAML(d)
		return errDiag(f, err)
	}},
	{"ikchain", ".ikchain.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animrootmotion.ParseIKChainYAML(d)
		return errDiag(f, err)
	}},
	{"drivers", ".drivers.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animrootmotion.ParseDriverYAML(d)
		return errDiag(f, err)
	}},
	{"matanim", ".matanim.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := animrootmotion.ParseMatAnimYAML(d)
		return errDiag(f, err)
	}},
	{"roadnet", ".roadnet.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenevertex.ParseRoadNet(d, false)
		return errDiag(f, err)
	}},
	{"hairguides", ".guides.yaml", func(f string, d []byte) []diag.Diagnostic {
		g, err := scenescatter.ParseHairGuides(d)
		if err == nil && (len(g.Guides) == 0 || len(g.Guides) > scenescatter.MaxHairGuides) {
			err = fmt.Errorf("%d guides", len(g.Guides))
		}
		for _, c := range g.Guides {
			if err == nil {
				_, err = scenescatter.NormalizeCurveSpec(c)
			}
		}
		return errDiag(f, err)
	}},
	{"texlayer", ".texlayer.yaml", func(f string, d []byte) []diag.Diagnostic {
		s, err := texl.ParseTexLayerSpec(d)
		if err == nil && s.Version != mediasprite.TexLayerVersion {
			err = fmt.Errorf("version %d", s.Version)
		}
		return errDiag(f, err)
	}},
	{"surfacetype", ".surfacetype.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := authorglb.ApplySurfaceTypesYAML(authorglb.BuiltinSurfaceTypes(), d)
		return errDiag(f, err)
	}},
	{"namelint", ".namelint.yaml", func(f string, d []byte) []diag.Diagnostic {
		base, err := authorglb.NameRulesFor("unreal")
		if err == nil {
			_, err = authorglb.ApplyNameRulesYAML(base, d)
		}
		return errDiag(f, err)
	}},
	{"budgetfit", ".budgetfit.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := glbrules.ParseBudgetFile(d)
		return errDiag(f, err)
	}},
	{"achievements", ".achievements.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := mediaachieve.ParseManifest(f, d)
		return errDiag(f, err)
	}},
	{"captions", ".captions.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := mediaaudioprep.ParseCaptionTable(f, d)
		return errDiag(f, err)
	}},
	{"statesmap", ".statesmap.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := spritestates.ParseMap(f, d)
		return errDiag(f, err)
	}},
	{"portrait", ".portrait.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := portrait.Parse(f, d)
		return errDiag(f, err)
	}},
	{"skeleton2d", ".skeleton.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := rig2d.ParseSkeleton(d)
		return errDiag(f, err)
	}},
	{"spriteshape", ".spriteshape.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := shapespec.Parse(d)
		return errDiag(f, err)
	}},
	{"tilemap3d", ".tilemap3d.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := mapspec.Parse(d)
		return errDiag(f, err)
	}},
	{"cardface", ".cardface.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := cardface.ParseLayout(f, d)
		return errDiag(f, err)
	}},
	{"cardset", ".cards.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := deck.ParseCardSet(d)
		return errDiag(f, err)
	}},
	{"palette", ".palette.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := palettecheck.Parse(f, d)
		return errDiag(f, err)
	}},
	{"cuekit", ".cuekit.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := cuekit.Parse(f, d)
		return errDiag(f, err)
	}},
	{"loottable", ".loottable.yaml", func(f string, d []byte) []diag.Diagnostic {
		s, err := loottable.Parse(d)
		if err != nil {
			return errDiag(f, err)
		}
		_, ds := loottable.Build(s, f, d, nil)
		return ds
	}},
	{"movelist", ".movelist.yaml", func(f string, d []byte) []diag.Diagnostic {
		m, err := movelist.Parse(f, d, true)
		if err == nil {
			_, err = m.MoveSet()
		}
		return errDiag(f, err)
	}},
	{"abilityicons", ".abilityicons.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := abilityart.ParseSpec(d)
		return errDiag(f, err)
	}},
	{"pipeline", ".pipeline.yaml", func(f string, d []byte) []diag.Diagnostic {
		var ds []diag.Diagnostic
		clicore.ParsePipelineYAML(d, func(line int, format string, args ...any) {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, File: f, Line: line, Message: fmt.Sprintf(format, args...)})
		})
		return ds
	}},
	{"foliagerules", ".foliagerules.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := sceneterrainfoliage.ParseRules(d)
		return errDiag(f, err)
	}},
	{"rigremap", ".remap.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := scenelod.ParseSkeletonRemap(d)
		return errDiag(f, err)
	}},
	{"geonodes", ".geonodes.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := geonodes.Compile(d, geonodes.Options{})
		return errDiag(f, err)
	}},
	{"link", ".link.yaml", func(f string, d []byte) []diag.Diagnostic {
		_, err := assetlink.Parse(f, d)
		return errDiag(f, err)
	}},
}

// errDiag reports a parser's error as one diagnostic.
func errDiag(file string, err error) []diag.Diagnostic {
	if err == nil {
		return nil
	}
	return []diag.Diagnostic{{Severity: diag.Error, File: file, Message: err.Error()}}
}

// TestSpecBudgetAndCoverage checks each of kiln's formats: its reference fits the token budget and names every key, alias and variant, and its description is consistent.
func TestSpecBudgetAndCoverage(t *testing.T) {
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		text := formspec.Spec(f)
		if n, budget := formspec.Tokens(text), specTokenBudget+specExampleTokens[kf.name]; n > budget {
			t.Errorf("kiln spec %s is about %d tokens, over the budget of %d", kf.name, n, budget)
		}
		if m := formspectest.MissingFromSpec(f); len(m) > 0 {
			t.Errorf("kiln spec %s never mentions %v", kf.name, m)
		}
		if errs := formspectest.CheckFormat(f); len(errs) > 0 {
			t.Errorf("%s: %s", kf.name, strings.Join(errs, "; "))
		}
	}
}

// formatFile is one authoring file the schema tests validate.
type formatFile struct {
	name string
	data []byte
}

// formatFiles collects every file of kiln's own formats the repository holds: files under the repository, the init templates, the authoring guide's snippets and each reference's example.
func formatFiles(t *testing.T) map[string][]formatFile {
	t.Helper()
	out := map[string][]formatFile{}
	add := func(name string, data []byte) {
		for _, kf := range kilnFormats {
			if strings.HasSuffix(name, kf.suffix) {
				out[kf.name] = append(out[kf.name], formatFile{name, data})
			}
		}
	}
	err := filepath.WalkDir(clitest1.RepoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			add(path, data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"sculpt", "cad", "assembly"} {
		files, _, _, err := clirestored.TemplateFiles(tmpl)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			add("init "+tmpl+": "+name, []byte(body))
		}
	}
	for _, b := range clitest3.ParseBlocks(t, clitest1.AuthoringDoc) {
		if b.Lang == "yaml" {
			add("authoring.md:"+strings.Fields(b.Marker)[0], []byte(b.Body))
		}
	}
	add("kiln soundscape -print-rules.rules.yaml", soundscaperules.DefaultRulesYAML())
	add("kiln pose save.pose.yaml", writtenPose(t))
	add("kiln collision -ragdoll.ragdoll.yaml", writtenRagdoll(t))
	add("kiln rig2d.skeleton.yaml", writtenSkeleton(t))
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		add("kiln spec "+kf.name+kf.suffix, []byte(f.Example))
		if f.BareKey != "" {
			// The same file as a bare list, which the decoder and the schema also take.
			var doc map[string]any
			if err := yaml.Unmarshal([]byte(f.Example), &doc); err != nil {
				t.Fatal(err)
			}
			bare, err := yaml.Marshal(doc[f.BareKey])
			if err != nil {
				t.Fatal(err)
			}
			add("kiln spec "+kf.name+" as a list"+kf.suffix, bare)
		}
	}
	return out
}

// writtenPose is a *.pose.yaml as kiln pose save writes it, every key of a bone set.
func writtenPose(t *testing.T) []byte {
	t.Helper()
	tr, rot, sc := [3]float64{0, 0.1, 0}, [3]float64{30, 0, 0}, [3]float64{1, 1, 1}
	q := [4]float64{0.258819, 0, 0, 0.965926}
	data, err := scenelod.MarshalPoseYAML(&scenelod.PoseAsset{Name: "nod", Source: "rig.glb", Clip: "idle", Time: 0.5, Bones: map[string]scenelod.BonePose{
		"Head": {Translation: &tr, Rotation: &rot, Quaternion: &q, Scale: &sc},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writtenSkeleton is a *.skeleton.yaml as kiln rig2d writes a guessed skeleton, with a part limited to some bones.
func writtenSkeleton(t *testing.T) []byte {
	t.Helper()
	data, err := (&rig2d.Skeleton{
		Bones: []rig2d.SkeletonBone{{Name: "root", Head: [2]float64{32, 60}, Tail: [2]float64{32, 40}}, {Name: "arm", Parent: "root", Head: [2]float64{32, 40}, Tail: [2]float64{50, 30}}},
		Parts: map[string]rig2d.SkeletonPart{"hero": {Bones: []string{"root", "arm"}, Bone: "root"}},
	}).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writtenRagdoll is a *.ragdoll.yaml as kiln collision -ragdoll writes it, fitted to a hip and a leg of capsule, box and sphere bodies.
func writtenRagdoll(t *testing.T) []byte {
	t.Helper()
	box := func(c, h cadcore.Vec3) []cadcore.Vec3 {
		var pts []cadcore.Vec3
		for i := range 8 {
			s := func(bit int) float64 {
				if i&bit != 0 {
					return 1
				}
				return -1
			}
			pts = append(pts, cadcore.Vec3{X: c.X + s(1)*h.X, Y: c.Y + s(2)*h.Y, Z: c.Z + s(4)*h.Z})
		}
		return pts
	}
	rag, err := collision.BuildRagdoll([]collision.RagdollBone{
		{Name: "Hips", JointPos: cadcore.Vec3{Y: 0.95}, Points: box(cadcore.Vec3{Y: 0.95}, cadcore.Vec3{X: 0.16, Y: 0.08, Z: 0.10})},
		{Name: "Head", Parent: "Hips", JointPos: cadcore.Vec3{Y: 1.05}, Points: box(cadcore.Vec3{Y: 1.15}, cadcore.Vec3{X: 0.09, Y: 0.1, Z: 0.09})},
		{Name: "LeftUpperLeg", Parent: "Hips", JointPos: cadcore.Vec3{X: 0.1, Y: 0.9}, Points: box(cadcore.Vec3{X: 0.1, Y: 0.68}, cadcore.Vec3{X: 0.07, Y: 0.22, Z: 0.07})},
		{Name: "LeftLowerLeg", Parent: "LeftUpperLeg", JointPos: cadcore.Vec3{X: 0.1, Y: 0.46}, Points: box(cadcore.Vec3{X: 0.1, Y: 0.26}, cadcore.Vec3{X: 0.055, Y: 0.2, Z: 0.055})},
	}, collision.RagdollOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := yaml.Marshal(rag)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestSchemaValidatesFormatFiles validates every file of kiln's formats in the repository that its parser accepts against the format's JSON Schema, with a small checker for the subset the schemas use, and checks the schema refuses a misspelt key.
func TestSchemaValidatesFormatFiles(t *testing.T) {
	files := formatFiles(t)
	for _, kf := range kilnFormats {
		schema, err := clibakemaps.FormatSchema(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, ff := range files[kf.name] {
			if ds := kf.parse(ff.name, ff.data); diag.HasErrors(ds) {
				continue
			}
			var doc any
			if err := yaml.Unmarshal(ff.data, &doc); err != nil {
				t.Fatalf("%s: %v", ff.name, err)
			}
			if errs := formspectest.Validate(schema, doc); len(errs) > 0 {
				t.Errorf("%s does not match the %s schema:\n%s", ff.name, kf.name, strings.Join(errs, "\n"))
			}
			checked++
		}
		if checked == 0 {
			t.Errorf("no %s file was validated", kf.name)
		}
		t.Logf("%s: %d files validated", kf.name, checked)
		var doc any
		if err := yaml.Unmarshal(files[kf.name][0].data, &doc); err != nil {
			t.Fatal(err)
		}
		switch d := doc.(type) {
		case map[string]any:
			if f, err := clibakemaps.KilnFormat(kf.name); err != nil {
				t.Fatal(err)
			} else if f.Map {
				// A mapping of names takes any name, so the misspelt key goes into the first entry.
				d[slices.Sorted(maps.Keys(d))[0]].(map[string]any)["versoin"] = 1
			} else {
				d["versoin"] = 1
			}
		case []any:
			d[0].(map[string]any)["versoin"] = 1
		}
		if errs := formspectest.Validate(schema, doc); len(errs) == 0 {
			t.Errorf("the %s schema accepts the unknown key versoin", kf.name)
		}
	}
}

// TestSpecExamplesBuild builds each reference's example, so the one example an agent sees is a file kiln accepts.
func TestSpecExamplesBuild(t *testing.T) {
	coarseMaps(t)
	t.Chdir(t.TempDir())
	for _, kf := range kilnFormats {
		f, err := clibakemaps.KilnFormat(kf.name)
		if err != nil {
			t.Fatal(err)
		}
		file := "example" + kf.suffix
		if ds := kf.parse(file, []byte(f.Example)); len(ds) > 0 {
			t.Errorf("kiln spec %s example: %v", kf.name, ds)
			continue
		}
		switch kf.name {
		case "assembly", "reference", "character", "batch", "localize", "scatter", "soundscape", "kitbash", "pose", "ragdoll", "lattice", "hooks", "rigidbody", "joints", "soundmap", "tween", "rbf", "ikchain", "drivers", "matanim", "surfacetype", "namelint", "budgetfit", "achievements", "captions", "statesmap", "portrait", "skeleton2d", "spriteshape", "tilemap3d", "cardface", "cardset", "palette", "cuekit", "pattern", "landmarks", "rigremap", "pipeline":
			continue // its parts, images, string tables, surfaces, models, rigs, sprites or scenes are files the example does not include, and a reference builds nothing
		}
		if err := os.WriteFile(file, []byte(f.Example), 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{kf.name, file}
		out := kf.name + ".glb"
		switch kf.name {
		case "texture":
			out = "maps" // a texture writes a directory of maps
		case "strokes":
			out = "strokes.png" // strokes write a flipbook sheet
		case "loottable":
			out = "example.loot.yaml"
		case "movelist":
			out = "example.moves.yaml"
		case "skin":
			args[0] = "skinmesh"
		case "geonodes":
			args[0] = "meshnodes"
		case "trim":
			args = []string{"trim", "guide", file, "-size", "64"} // a sheet alone renders only its guide
			out = "trim.png"
		case "hairguides":
			args = []string{"gen", "mesh", "haircard", "-guides", file}
		}
		args = append(args, "-o", out)
		if kf.name == "texlayer" {
			args = []string{"texlayer", file, "-out-dir", "texlayer", "-size", "16"} // a texture set is a directory of maps
		}
		if kf.name == "abilityicons" {
			args = []string{"abilityicons", file, "-o", "icons"} // icons, an atlas and NSGo Game's data files are a directory
		}
		if kf.name == "link" {
			// The example links the test crate, whose variant, slot and morph target it names.
			if err := os.WriteFile("crate.glb", assetlinktest.Source(t, 0.3), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if kf.name == "foliagerules" {
			args = []string{"terrain", "-resolution", "33", "-erode", "200", "-engine", "nsgo", "-out-dir", "foliage", "-foliage", file} // foliage rules are layers of an exported terrain
		}
		if code, stdout, stderr := clitest1.RunApp(t, nil, append(args, "-json")...); code != clicore.ExitOK {
			t.Errorf("kiln %s of the spec example: exit %d\n%s\n%s", kf.name, code, stdout, stderr)
		}
	}
}

// TestSculptStartersShowStructure checks the two sculpts an agent starts from, the kiln spec sculpt example and the kiln init -template sculpt creature: each shows a detail layer, a sharp primitive joined with k: 0, a separate-surface group and a colour or material edge with its own colorBlend, and kiln check finds nothing to warn about in either, so neither teaches a few blended blobs.
func TestSculptStartersShowStructure(t *testing.T) {
	coarseMaps(t)
	dir := t.TempDir()
	f, err := clibakemaps.KilnFormat("sculpt")
	if err != nil {
		t.Fatal(err)
	}
	example := clitest1.WriteTestFile(t, filepath.Join(dir, "example.sculpt.yaml"), f.Example)
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "sculpt", filepath.Join(dir, "init")); code != clicore.ExitOK {
		t.Fatalf("init -template sculpt: exit %d\n%s", code, stderr)
	}
	for _, file := range []string{example, filepath.Join(dir, "init", "creature.sculpt.yaml")} {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "nsgo.dev/kiln/docs/authoring") {
				t.Error("no comment points at the authoring guide")
			}
			doc, ds := sceneparams.ParseSculpt(file, data)
			if len(ds) > 0 {
				t.Fatalf("parse: %v", ds)
			}
			detail := len(doc.Detail) > 0
			separate := map[string]bool{}
			for _, g := range doc.Groups {
				detail = detail || len(g.Detail) > 0
				if g.Surface == "separate" {
					separate[g.Name] = true
				}
			}
			var sharp, seam, shelled bool
			for _, p := range doc.Primitives {
				detail = detail || len(p.Detail) > 0
				sharp = sharp || p.Sharp && p.K != nil && *p.K == 0
				seam = seam || p.ColorBlend != nil && (p.Material != "" || p.Color != "")
				shelled = shelled || separate[p.Group]
			}
			if !detail || !sharp || !shelled || !seam {
				t.Errorf("detail layer %v, sharp primitive with k: 0 %v, member of a separate group %v, colour edge with its own colorBlend %v; want all", detail, sharp, shelled, seam)
			}
			_, stdout, _ := clitest1.RunCapture(t, "check", file, "-json")
			var checked clicore.JSONResult
			clitest1.DecodeOne(t, stdout, &checked)
			for _, d := range checked.Diagnostics {
				if d.Severity != diag.Info {
					t.Errorf("kiln check: %s %s %s: %s", d.Severity, d.Code, d.Field, d.Message)
				}
			}
			_, stdout, stderr := clitest1.RunCapture(t, "sculpt", file, "-json", "-o", filepath.Join(t.TempDir(), "out.glb"))
			var built clicore.SculptResult
			clitest1.DecodeOne(t, stdout, &built)
			if built.FeatureVertices == 0 || len(built.Shells) == 0 || len(built.Materials) < 2 {
				t.Errorf("kiln sculpt: %d crease vertices, %d separate shells, %d materials; want a crease, a shell and a material seam\n%s", built.FeatureVertices, len(built.Shells), len(built.Materials), stderr)
			}
		})
	}
}

// TestSchemaAndSpecCommands checks the commands' arguments: kiln schema still writes the scene schema by default, each format's schema is draft 2020-12 JSON, every spec prints, and an unknown format is a usage error.
func TestSchemaAndSpecCommands(t *testing.T) {
	_, def, _ := clitest1.RunApp(t, nil, "schema")
	_, sc, _ := clitest1.RunApp(t, nil, "schema", "scene")
	if def == "" || def != sc {
		t.Error("kiln schema no longer writes the scene schema by default")
	}
	for _, name := range clibakemaps.FormatNames {
		code, stdout, stderr := clitest1.RunApp(t, nil, "schema", name)
		var s map[string]any
		if code != clicore.ExitOK || json.Unmarshal([]byte(stdout), &s) != nil {
			t.Fatalf("kiln schema %s: exit %d, %s", name, code, stderr)
		}
		if game := authoruv.IsGameFormat(name); !game && s["$schema"] != formspec.SchemaDraft || game && s["$schema"] != jsonschema.Draft07 {
			t.Errorf("kiln schema %s: $schema %v", name, s["$schema"])
		}
		if code, stdout, stderr := clitest1.RunApp(t, nil, "spec", name); code != clicore.ExitOK || !strings.HasPrefix(stdout, "kiln "+name+": ") {
			t.Errorf("kiln spec %s: exit %d, %q, %s", name, code, stdout, stderr)
		}
	}
	if code, stdout, _ := clitest1.RunApp(t, nil, "spec", "-full"); code != clicore.ExitOK || strings.Count(stdout, "\n") != len(clibakemaps.FormatNames)+1 {
		t.Errorf("kiln spec -full: exit %d\n%s", code, stdout)
	}
	for _, args := range [][]string{{"spec", "mesh"}, {"schema", "cad", "sculpt"}} {
		if code, _, _ := clitest1.RunApp(t, nil, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// gameFormatParsers are NSGo Game's formats other than the scene, with their file suffix and the upstream parser kiln loads them with.
var gameFormatParsers = []struct {
	name, suffix string
	parse        func(data []byte) error
}{
	{"material", ".material.yaml", func(d []byte) error { _, err := resource.ParseAs[*resource.Material](d); return err }},
	{"animation", ".animation.yaml", func(d []byte) error { _, err := resource.ParseAs[*resource.Animation](d); return err }},
	{"cutscene", ".cutscene.yaml", func(d []byte) error { _, err := cutscene.Parse(d); return err }},
}

// TestGameFormatSchemas checks the material, animation and cutscene descriptions against the upstream parsers: each reference's example parses, every such file in the repository and the init templates that the parser accepts matches the schema, the schema refuses a misspelt key, and the material reference names the keys only the raster renderers draw.
func TestGameFormatSchemas(t *testing.T) {
	files := map[string][]formatFile{}
	add := func(name string, data []byte) {
		for _, g := range gameFormatParsers {
			if strings.HasSuffix(name, g.suffix) {
				files[g.name] = append(files[g.name], formatFile{name, data})
			}
		}
	}
	err := filepath.WalkDir(clitest1.RepoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			add(path, data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tmpl := range []string{"character", "prop", "scene", "assembly"} {
		tf, _, _, err := clirestored.TemplateFiles(tmpl)
		if err != nil {
			t.Fatal(err)
		}
		for name, body := range tf {
			add("init "+tmpl+": "+name, []byte(body))
		}
	}
	for _, g := range gameFormatParsers {
		if err := g.parse([]byte(authoruv.GameFormatExample(g.name))); err != nil {
			t.Errorf("kiln spec %s example: %v", g.name, err)
		}
		add("kiln spec "+g.name+g.suffix, []byte(authoruv.GameFormatExample(g.name)))
		s, err := authoruv.GameFormatSchema(g.name)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, ff := range files[g.name] {
			if g.parse(ff.data) != nil {
				continue
			}
			if err := s.ValidateYAML(ff.data); err != nil {
				t.Errorf("%s does not match the %s schema: %v", ff.name, g.name, err)
			}
			checked++
		}
		if checked < 2 {
			t.Errorf("only %d %s files validated", checked, g.name)
		}
		bad := append([]byte("versoin: 1\n"), authoruv.GameFormatExample(g.name)...)
		if s.ValidateYAML(bad) == nil {
			t.Errorf("the %s schema accepts the unknown key versoin", g.name)
		}
	}
	_, spec, _ := clitest1.RunApp(t, nil, "spec", "material", "-full")
	for _, want := range []string{"transmission:n", "ior:n", "clearcoatRoughness:n", "pathtrace"} {
		if !strings.Contains(spec, want) {
			t.Errorf("kiln spec material does not mention %s", want)
		}
	}
	_, schema, _ := clitest1.RunApp(t, nil, "schema", "material")
	if !strings.Contains(schema, "index of refraction") {
		t.Error("kiln schema material does not describe ior")
	}
}
