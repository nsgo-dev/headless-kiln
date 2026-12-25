package sceneface_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/vrmtest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

var vrmFixtures = []struct {
	version string
	data    func() []byte
}{
	{"1.0", vrmtest.VRM1},
	{"0.x", vrmtest.VRM0},
}

// wantExpressions are the fixture's expressions as ImportVRM lists them: presets in VRM 1.0's order, then the custom one.
var wantExpressions = []string{"happy", "surprised", "aa", "blink", "blinkLeft", "Wink_Smile"}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func nearVec(t *testing.T, what string, got math3d.Vec3, want [3]float32) {
	t.Helper()
	if !near(float64(got.X), float64(want[0]), 1e-6) || !near(float64(got.Y), float64(want[1]), 1e-6) || !near(float64(got.Z), float64(want[2]), 1e-6) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// vrmExt reads the VRMC_vrm extension of a loaded document.
func vrmExt(t *testing.T, doc *gltf.Document) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(doc.Extensions["VRMC_vrm"], &v); err != nil {
		t.Fatalf("VRMC_vrm: %v", err)
	}
	return v
}

func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }

// TestImportVRM imports the fixture avatar as VRM 1.0 and as VRM 0.x: both come out the same avatar facing +Z, the human bones' nodes named for their roles, each expression baked into a morph target of its name holding the weighted sum of its binds, the springs and colliders a VRMC_springBone NSGo Game loads, and the material binds and VRM 0.x MToon settings reported as left out.
func TestImportVRM(t *testing.T) {
	for _, fx := range vrmFixtures {
		t.Run(fx.version, func(t *testing.T) {
			out, rep, err := sceneface.ImportVRM(fx.data())
			if err != nil {
				t.Fatal(err)
			}
			if rep.Version != fx.version || rep.Turned != (fx.version == "0.x") {
				t.Errorf("version %q turned %v", rep.Version, rep.Turned)
			}
			if !slices.Equal(rep.Expressions, wantExpressions) {
				t.Errorf("expressions %v, want %v", rep.Expressions, wantExpressions)
			}
			if rep.Springs != len(vrmtest.Chains) || rep.Colliders != len(vrmtest.Colliders) {
				t.Errorf("%d springs and %d colliders, want %d and %d", rep.Springs, rep.Colliders, len(vrmtest.Chains), len(vrmtest.Colliders))
			}
			if rep.Bones["leftThumbMetacarpal"] != "J_Bip_L_Thumb1" || rep.Bones["hips"] != "J_Bip_C_Hips" || len(rep.Bones) != 16 {
				t.Errorf("bones %v", rep.Bones)
			}
			kinds := map[string]string{}
			for _, d := range rep.Dropped {
				kinds[d.Kind] = d.Target
			}
			// kiln vrm writes its own meta, first-person and look-at settings, so the import warns of the source's for both versions; VRM 0.x keeps its look-at settings under firstPerson.
			lookAt := "lookAt"
			if fx.version == "0.x" {
				lookAt = "firstPerson"
			}
			if kinds["materialBinds"] != "Wink_Smile" || (fx.version == "0.x") != (kinds["materialProperties"] != "") || kinds[lookAt] == "" || kinds["meta"] == "" {
				t.Errorf("dropped %+v", rep.Dropped)
			}
			if !slices.ContainsFunc(rep.Dropped, func(d scenelod.VRMDropped) bool { return d.Kind == "meta" && strings.Contains(d.Detail, "by Kiln,") }) {
				t.Errorf("no meta warning naming the source's author in %+v", rep.Dropped)
			}

			doc, err := gltf.Load(out, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The joints stand where the VRM 1.0 file has them, named for their roles.
			for i, j := range vrmtest.Joints {
				n := doc.Nodes[i+1]
				want := j.Name
				if j.Role != "" {
					want = strings.ToUpper(j.Role[:1]) + j.Role[1:]
				}
				if n.Name != want {
					t.Errorf("node %d is %q, want %q", i+1, n.Name, want)
				}
				nearVec(t, want+" translation", n.Translation, j.Offset)
			}
			// Each joint's inverse bind matrix still undoes its rest transform.
			sk := doc.Skins[0]
			for k, ni := range sk.Joints {
				m := doc.Nodes[ni].WorldMatrix.Mul(sk.InverseBindMatrices[k])
				if p := m.TransformPoint(math3d.Vec3{X: 1, Y: 2, Z: 3}); !near(float64(p.Sub(math3d.Vec3{X: 1, Y: 2, Z: 3}).Len()), 0, 1e-5) {
					t.Errorf("joint %s: world times inverse bind moves a point to %v", doc.Nodes[ni].Name, p)
				}
			}
			// The vertices and the baked targets, which hold the weighted sum of each expression's binds.
			mesh := doc.Meshes[0]
			names := mesh.MorphTargetNames()
			wantNames := append(slices.Clone(vrmtest.Targets), "happy", "aa", "blink", "blinkLeft", "Wink_Smile")
			if !slices.Equal(names, wantNames) {
				t.Fatalf("targets %v, want %v", names, wantNames)
			}
			for p, prim := range mesh.Primitives {
				for v := range 3 {
					nearVec(t, "position", prim.Positions[v], vrmtest.Positions[p][v])
				}
				for _, e := range vrmtest.Expressions {
					ti := slices.Index(names, e.Name)
					for v := range 3 {
						var want, wantN [3]float32
						for _, b := range e.Binds {
							bt := slices.Index(vrmtest.Targets, b.Target)
							d, nd := vrmtest.Delta(p, bt, v), vrmtest.NormalDelta(p, bt, v)
							for c := range 3 {
								want[c] += float32(b.Weight) * d[c]
								wantN[c] += float32(b.Weight) * nd[c]
							}
						}
						nearVec(t, e.Name+" delta", prim.Targets[ti].Positions[v], want)
						nearVec(t, e.Name+" normal delta", prim.Targets[ti].Normals[v], wantN)
					}
				}
			}
			if len(mesh.Weights) != len(names) {
				t.Errorf("%d weights for %d targets", len(mesh.Weights), len(names))
			}

			// VRMC_vrm binds each expression to its own target and keeps its settings.
			vrm := vrmExt(t, doc)
			exprs := obj(vrm["expressions"])
			preset, custom := obj(exprs["preset"]), obj(exprs["custom"])
			for _, e := range vrmtest.Expressions {
				group := preset
				if e.Custom {
					group = custom
				}
				ex := obj(group[e.Name])
				binds, _ := ex["morphTargetBinds"].([]any)
				if len(binds) != 1 || obj(binds[0])["index"] != float64(slices.Index(names, e.Name)) || obj(binds[0])["weight"] != 1.0 || obj(binds[0])["node"] != 0.0 {
					t.Errorf("%s binds %v", e.Name, binds)
				}
				if ex["isBinary"] != e.IsBinary {
					t.Errorf("%s isBinary %v, want %v", e.Name, ex["isBinary"], e.IsBinary)
				}
			}
			if fx.version == "1.0" && obj(preset["happy"])["overrideBlink"] != "block" {
				t.Errorf("happy lost its overrideBlink: %v", preset["happy"])
			}
			human := obj(obj(vrm["humanoid"])["humanBones"])
			if obj(human["leftThumbMetacarpal"])["node"] != 13.0 || len(human) != 16 {
				t.Errorf("humanBones %v", human)
			}
			if fx.version == "0.x" {
				meta := obj(vrm["meta"])
				if meta["name"] != "Fixture" || meta["avatarPermission"] != "everyone" || meta["commercialUsage"] != "personalProfit" || meta["modification"] != "allowModificationRedistribution" || meta["allowRedistribution"] != true {
					t.Errorf("migrated meta %v", meta)
				}
			}

			// The springs and colliders, in the VRM 1.0 file's frame.
			sb, err := doc.SpringBone()
			if err != nil || sb == nil {
				t.Fatalf("springs %v: %v", sb, err)
			}
			for si, ch := range vrmtest.Chains {
				s := sb.Springs[si]
				if s.Name != "Hair" || len(s.Joints) != len(ch) || !slices.Equal(s.ColliderGroups, []int{0, 1}) {
					t.Fatalf("spring %d: %+v", si, s)
				}
				for k, j := range s.Joints {
					if j.Node != ch[k]+1 || !near(float64(j.Stiffness), vrmtest.Stiffness, 1e-6) || !near(float64(j.GravityPower), vrmtest.GravityPower, 1e-6) ||
						!near(float64(j.DragForce), vrmtest.Drag, 1e-6) || !near(float64(j.HitRadius), vrmtest.HitRadius, 1e-6) {
						t.Errorf("spring %d joint %d: %+v", si, k, j)
					}
					nearVec(t, "gravity", j.GravityDir, vrmtest.Gravity)
				}
			}
			for ci, c := range vrmtest.Colliders {
				got := sb.Colliders[ci]
				if got.Node != c.At+1 || got.Shape.Kind != gltf.VRMCColliderSphere || !near(float64(got.Shape.Radius), float64(c.Radius), 1e-6) {
					t.Errorf("collider %d: %+v", ci, got)
				}
				nearVec(t, "collider offset", got.Shape.Offset, c.Offset)
			}
			if len(sb.ColliderGroups) != 2 || !slices.Equal(sb.ColliderGroups[1].Colliders, []int{1, 2}) {
				t.Errorf("collider groups %+v", sb.ColliderGroups)
			}

			again, _, err := sceneface.ImportVRM(fx.data())
			if err != nil || !bytes.Equal(again, out) {
				t.Errorf("a second import differs (%v)", err)
			}
		})
	}
}

// TestImportVRMRoundTrip loads each imported fixture as a scene and writes it back with EncodeVRM: the human bones, every expression (the custom one with its settings), the springs and the colliders come through, and importing that VRM again finds them all, its targets already named for its expressions.
func TestImportVRMRoundTrip(t *testing.T) {
	for _, fx := range vrmFixtures {
		t.Run(fx.version, func(t *testing.T) {
			glb, _, err := sceneface.ImportVRM(fx.data())
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "avatar.glb"), glb, 0o644); err != nil {
				t.Fatal(err)
			}
			sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "wrap.scene.yaml"), scenecore8.WrapModelYAML("avatar", "avatar", "avatar.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
			if err != nil || diag.HasErrors(ds) {
				t.Fatalf("load: %v %v", err, ds)
			}
			vrm, rep, err := sceneface.EncodeVRM(sc.Built, scenelod.VRMOptions{Meta: scenelod.VRMMeta{Name: "Fixture", Authors: []string{"Kiln"}}, Look: scenelod.DefaultMToonLook, Source: glb})
			if err != nil {
				t.Fatal(err)
			}
			for _, b := range append(slices.Clone(scenelod.VrmRequiredBones), "leftThumbMetacarpal") {
				if rep.Bones[b] == "" {
					t.Errorf("no %s in %v", b, rep.Bones)
				}
			}
			for _, e := range wantExpressions {
				if !slices.Equal(rep.Expressions[e], []string{e}) {
					t.Errorf("%s binds %v", e, rep.Expressions[e])
				}
			}
			if rep.Springs != len(vrmtest.Chains) || rep.Colliders != len(vrmtest.Colliders) {
				t.Errorf("%d springs and %d colliders", rep.Springs, rep.Colliders)
			}
			doc, err := gltf.Load(vrm, nil)
			if err != nil {
				t.Fatal(err)
			}
			ex := vrmExt(t, doc)
			wink := obj(obj(obj(ex["expressions"])["custom"])["Wink_Smile"])
			if wink["isBinary"] != true {
				t.Errorf("Wink_Smile %v", wink)
			}
			// An emotion whose source leaves overrideBlink out does not block blinking, though kiln's own default for one would.
			preset := obj(obj(ex["expressions"])["preset"])
			if s := obj(preset["surprised"]); s["overrideBlink"] != "none" || s["overrideMouth"] != "none" {
				t.Errorf("surprised %v", s)
			}
			if h := obj(preset["happy"]); fx.version == "1.0" && (h["overrideBlink"] != "block" || h["overrideMouth"] != "blend") {
				t.Errorf("happy %v", h)
			}
			sb, err := doc.SpringBone()
			if err != nil || sb == nil || len(sb.Springs) != len(vrmtest.Chains) {
				t.Fatalf("springs %+v: %v", sb, err)
			}
			for si, ch := range vrmtest.Chains {
				for k, j := range sb.Springs[si].Joints {
					if got, want := doc.Nodes[j.Node].Name, vrmtest.Joints[ch[k]].Name; got != want {
						t.Errorf("spring %d joint %d is %s, want %s", si, k, got, want)
					}
				}
			}

			_, back, err := sceneface.ImportVRM(vrm)
			if err != nil {
				t.Fatal(err)
			}
			if back.Version != "1.0" || !slices.Equal(back.Expressions, wantExpressions) || back.Springs != len(vrmtest.Chains) || back.Colliders != len(vrmtest.Colliders) {
				t.Errorf("re-import %+v", back)
			}
		})
	}
}

// TestImportVRMRefusesOther refuses a glTF that is not a VRM.
func TestImportVRMRefusesOther(t *testing.T) {
	data := vrmtest.VRM1()
	plain := bytes.Replace(data, []byte(`"VRMC_vrm"`), []byte(`"KILN_xxx"`), -1)
	if _, _, err := sceneface.ImportVRM(plain); err == nil || !strings.Contains(err.Error(), "neither") {
		t.Errorf("error %v", err)
	}
}

// editVRM rewrites the JSON document of the VRM 1.0 fixture with edit.
func editVRM(t *testing.T, edit func(doc map[string]any)) []byte {
	t.Helper()
	return editGLB(t, vrmtest.VRM1(), edit)
}

// editGLB rewrites the JSON document of the binary glTF data with edit.
func editGLB(t *testing.T, data []byte, edit func(doc map[string]any)) []byte {
	t.Helper()
	parts, bin, err := scenelod.GlbParts(data)
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{}
	for k, raw := range parts {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		doc[k] = v
	}
	edit(doc)
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(jb, bin)
}

// weightsVRM is the VRM 1.0 fixture with a second node on its mesh, which has weights of its own, and three clips: linear drives both nodes' morph weights through one sampler, cubic the first node's with a cubic spline, and pointer the first node's through an animation pointer.
func weightsVRM(t *testing.T) []byte {
	t.Helper()
	n := len(vrmtest.Targets)
	parts, bin, err := scenelod.GlbParts(editVRM(t, func(doc map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{}
	for k, raw := range parts {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		doc[k] = v
	}
	floats := func(vals []float32, bounds bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views, accessors := doc["bufferViews"].([]any), doc["accessors"].([]any)
		doc["bufferViews"] = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": 4 * len(vals)})
		acc := map[string]any{"bufferView": len(views), "componentType": 5126, "count": len(vals), "type": "SCALAR"}
		if bounds {
			acc["min"], acc["max"] = []float32{slices.Min(vals)}, []float32{slices.Max(vals)}
		}
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		doc["accessors"] = append(accessors, acc)
		return len(accessors)
	}
	ramp := func(count int) []float32 {
		out := make([]float32, count)
		for i := range out {
			out[i] = float32(i%7) / 8
		}
		return out
	}
	times := floats([]float32{0, 0.5, 1}, true)
	linear, cubic := floats(ramp(3*n), false), floats(ramp(9*n), false)
	nodes := doc["nodes"].([]any)
	second := len(nodes)
	weights := make([]float32, n)
	weights[0] = 0.25
	doc["nodes"] = append(nodes, map[string]any{"name": "Copy", "mesh": 0, "weights": weights})
	scene := obj(doc["scenes"].([]any)[0])
	scene["nodes"] = append(scene["nodes"].([]any), second)
	channel := func(node int) map[string]any {
		return map[string]any{"sampler": 0, "target": map[string]any{"node": node, "path": "weights"}}
	}
	doc["animations"] = []any{
		map[string]any{"name": "linear", "samplers": []any{map[string]any{"input": times, "output": linear}}, "channels": []any{channel(0), channel(second)}},
		map[string]any{"name": "cubic", "samplers": []any{map[string]any{"input": times, "output": cubic, "interpolation": "CUBICSPLINE"}}, "channels": []any{channel(0)}},
		map[string]any{"name": "pointer", "samplers": []any{map[string]any{"input": times, "output": linear}}, "channels": []any{
			map[string]any{"sampler": 0, "target": map[string]any{"path": "pointer", "extensions": map[string]any{"KHR_animation_pointer": map[string]any{"pointer": "/nodes/0/weights"}}}}}},
	}
	doc["extensionsUsed"] = append(doc["extensionsUsed"].([]any), "KHR_animation_pointer")
	obj(doc["buffers"].([]any)[0])["byteLength"] = len(bin)
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(jb, bin)
}

// TestImportVRMWeightsAnimation imports an avatar whose clips drive the morph weights of a mesh the import adds targets to: the output passes the glTF validator, the clips give the source's targets the values they had, between keys too, and the added ones 0, and a node's own weights cover them all.
func TestImportVRMWeightsAnimation(t *testing.T) {
	data := weightsVRM(t)
	valid := func(what string, glb []byte) {
		t.Helper()
		for _, m := range gltfvalidate.Validate(glb, what, gltfvalidate.Options{}).Issues.Messages {
			if m.Severity == gltfvalidate.SeverityError {
				t.Fatalf("%s: %s %s: %s", what, m.Code, m.Pointer, m.Message)
			}
		}
	}
	valid("source", data)
	out, _, err := sceneface.ImportVRM(data)
	if err != nil {
		t.Fatal(err)
	}
	valid("import", out)
	src, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	was, is := len(vrmtest.Targets), len(doc.Meshes[0].MorphTargetNames())
	if is <= was {
		t.Fatalf("the import added no targets: %d", is)
	}
	same := func(what string, got, want []float32) {
		t.Helper()
		if len(want) != was || len(got) != is {
			t.Errorf("%s: %d weights, the source has %d, want %d and %d", what, len(got), len(want), is, was)
			return
		}
		for i, w := range got {
			var x float32
			if i < was {
				x = want[i]
			}
			if !near(float64(w), float64(x), 1e-6) {
				t.Errorf("%s: weight %d is %v, want %v", what, i, w, x)
			}
		}
	}
	for ai := range src.Animations {
		a, b := &src.Animations[ai], &doc.Animations[ai]
		if len(a.Channels) != len(b.Channels) || len(a.Pointers) != len(b.Pointers) || len(a.Channels)+len(a.Pointers) == 0 {
			t.Fatalf("clip %s: %d and %d channels, the source %d and %d", a.Name, len(b.Channels), len(b.Pointers), len(a.Channels), len(a.Pointers))
		}
		for _, at := range []float32{0, 0.2, 0.5, 0.8, 1} {
			want, got := a.Sample(at), b.Sample(at)
			for i := range want {
				same(a.Name, got[i].Weights, want[i].Weights)
			}
			for i := range a.Pointers {
				same(a.Name, b.Pointers[i].Sample(at), a.Pointers[i].Sample(at))
			}
		}
	}
	last := len(src.Nodes) - 1
	same("node weights", doc.Nodes[last].Weights, src.Nodes[last].Weights)
}

// TestImportVRMRefusesDamaged refuses avatars whose glTF JSON is damaged in ways the loader reads past, naming the place, rather than writing them into the .glb.
func TestImportVRMRefusesDamaged(t *testing.T) {
	at := func(doc map[string]any, list string, i int) map[string]any { return obj(doc[list].([]any)[i]) }
	for name, c := range map[string]struct {
		edit func(doc map[string]any)
		want string
	}{
		"null translation": {func(doc map[string]any) { at(doc, "nodes", 1)["translation"] = nil }, "/nodes/1/translation"},
		"view without a length": {func(doc map[string]any) {
			doc["bufferViews"] = append(doc["bufferViews"].([]any), map[string]any{"buffer": 0})
		}, "Property 'byteLength' must be defined"},
		"accessor without a count": {func(doc map[string]any) {
			doc["accessors"] = append(doc["accessors"].([]any), map[string]any{"componentType": 5126, "type": "SCALAR"})
		}, "Property 'count' must be defined"},
		"primitive without attributes": {func(doc map[string]any) {
			for _, p := range at(doc, "meshes", 0)["primitives"].([]any) {
				obj(p)["attributes"] = map[string]any{}
			}
		}, "/meshes/0/primitives/0/attributes"},
	} {
		_, _, err := sceneface.ImportVRM(editVRM(t, c.edit))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one naming %q", name, err, c.want)
		}
	}
}

// TestImportVRMReportsReadableErrors imports an avatar whose emission is out of the specification's range, as avatars in use have, and reports it.
func TestImportVRMReportsReadableErrors(t *testing.T) {
	data := editVRM(t, func(doc map[string]any) {
		obj(doc["materials"].([]any)[0])["emissiveFactor"] = []float64{2, 1, 1}
	})
	_, rep, err := sceneface.ImportVRM(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Dropped, func(d scenelod.VRMDropped) bool {
		return d.Kind == "glTF error" && strings.HasPrefix(d.Target, "/materials/0/emissiveFactor") && strings.Contains(d.Detail, "VALUE_NOT_IN_RANGE")
	}) {
		t.Errorf("no report of the emission in %+v", rep.Dropped)
	}
}

// TestImportVRMRefusesNullEntry refuses a file whose human bone is on a null node rather than panicking.
func TestImportVRMRefusesNullEntry(t *testing.T) {
	data := editVRM(t, func(doc map[string]any) {
		nodes := doc["nodes"].([]any)
		doc["nodes"] = append(nodes, nil)
		bones := obj(obj(obj(obj(doc["extensions"])["VRMC_vrm"])["humanoid"])["humanBones"])
		bones["jaw"] = map[string]any{"node": len(nodes)}
	})
	if _, _, err := sceneface.ImportVRM(data); err == nil || !strings.Contains(err.Error(), "is not an object") {
		t.Errorf("error %v", err)
	}
}

// TestImportVRMRefusesCompressedVRM0 refuses a VRM 0.x file with Draco or meshopt geometry, whose vertices turn could not reach, rather than turning only its skeleton.
func TestImportVRMRefusesCompressedVRM0(t *testing.T) {
	for name, edit := range map[string]func(doc map[string]any){
		"KHR_draco_mesh_compression": func(doc map[string]any) {
			prim := obj(obj(doc["meshes"].([]any)[0])["primitives"].([]any)[0])
			prim["extensions"] = map[string]any{"KHR_draco_mesh_compression": map[string]any{"bufferView": 0, "attributes": map[string]any{"POSITION": 0}}}
		},
		"EXT_meshopt_compression": func(doc map[string]any) {
			view := obj(doc["bufferViews"].([]any)[0])
			view["extensions"] = map[string]any{"EXT_meshopt_compression": map[string]any{"buffer": 0, "byteLength": 1, "byteStride": 4, "count": 1, "mode": "ATTRIBUTES"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			data := editGLB(t, vrmtest.VRM0(), edit)
			if _, _, err := sceneface.ImportVRM(data); err == nil || !strings.Contains(err.Error(), "vrm import: ") || !strings.Contains(err.Error(), name+", which a VRM 0.x avatar cannot be turned") {
				t.Errorf("error %v", err)
			}
		})
	}
}

// TestImportVRMBothExtensions reads a file with both VRMC_vrm and VRM as VRM 1.0, leaves the VRM 0.x object out and reports it.
func TestImportVRMBothExtensions(t *testing.T) {
	data := editVRM(t, func(doc map[string]any) {
		obj(doc["extensions"])["VRM"] = map[string]any{"specVersion": "0.0"}
		doc["extensionsUsed"] = append(doc["extensionsUsed"].([]any), "VRM")
	})
	out, rep, err := sceneface.ImportVRM(data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Version != "1.0" || !slices.ContainsFunc(rep.Dropped, func(d scenelod.VRMDropped) bool { return d.Kind == "VRM" }) {
		t.Errorf("version %q dropped %+v", rep.Version, rep.Dropped)
	}
	parts, _, err := scenelod.GlbParts(out)
	if err != nil {
		t.Fatal(err)
	}
	var exts map[string]json.RawMessage
	var used []string
	if err := json.Unmarshal(parts["extensions"], &exts); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(parts["extensionsUsed"], &used); err != nil {
		t.Fatal(err)
	}
	if exts["VRM"] != nil || slices.Contains(used, "VRM") {
		t.Errorf("extensions %v used %v still carry VRM", slices.Sorted(maps.Keys(exts)), used)
	}
}
