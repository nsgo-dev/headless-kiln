package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type amergeTestChan struct {
	node          int
	path          string
	interpolation string
	times         []float32
	values        []float32
}

type amergeTestAnim struct {
	name     string
	channels []amergeTestChan
}

// amergeBuildTestGLB constructs a minimal valid binary glTF (.glb) with named bone nodes
// (parented in a chain 0 -> 1 -> 2 ...), optional skinned mesh, and animations.
func amergeBuildTestGLB(t *testing.T, nodeNames []string, withMeshAndSkin bool, anims []amergeTestAnim) []byte {
	t.Helper()

	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	addUint16Acc := func(vals []uint16, typ string, comps int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint16(bin, v)
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 2,
		})
		idx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5123,
			"count":         len(vals) / comps,
			"type":          typ,
		})
		return idx
	}

	nodes := make([]map[string]any, 0, len(nodeNames)+1)
	joints := make([]int, 0, len(nodeNames))
	for i, name := range nodeNames {
		nd := map[string]any{
			"name":        name,
			"translation": []float32{0, float32(i) * 0.5, 0},
		}
		if i+1 < len(nodeNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
		joints = append(joints, i)
	}

	sceneRoots := []int{}
	if len(nodeNames) > 0 {
		sceneRoots = append(sceneRoots, 0)
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
	}

	if withMeshAndSkin {
		posAcc := addFloatAcc([]float32{
			0, 0, 0,
			1, 0, 0,
			0, 1, 0,
		}, "VEC3", 3, false)
		jointsAcc := addUint16Acc([]uint16{
			0, 0, 0, 0,
			0, 0, 0, 0,
			0, 0, 0, 0,
		}, "VEC4", 4)
		weightsAcc := addFloatAcc([]float32{
			1, 0, 0, 0,
			1, 0, 0, 0,
			1, 0, 0, 0,
		}, "VEC4", 4, false)

		ibmVals := make([]float32, 0, len(joints)*16)
		for range joints {
			ibmVals = append(ibmVals,
				1, 0, 0, 0,
				0, 1, 0, 0,
				0, 0, 1, 0,
				0, 0, 0, 1,
			)
		}
		ibmAcc := addFloatAcc(ibmVals, "MAT4", 16, false)

		meshNodeIdx := len(nodes)
		nodes = append(nodes, map[string]any{
			"name": "HeroMesh",
			"mesh": 0,
			"skin": 0,
		})
		sceneRoots = append(sceneRoots, meshNodeIdx)

		doc["meshes"] = []map[string]any{
			{
				"name": "HeroBody",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{
							"POSITION":  posAcc,
							"JOINTS_0":  jointsAcc,
							"WEIGHTS_0": weightsAcc,
						},
					},
				},
			},
		}
		doc["skins"] = []map[string]any{
			{
				"name":                "HeroRig",
				"inverseBindMatrices": ibmAcc,
				"joints":              joints,
			},
		}
	}

	doc["scenes"] = []map[string]any{{"nodes": sceneRoots}}
	doc["nodes"] = nodes

	if len(anims) > 0 {
		outAnims := make([]map[string]any, 0, len(anims))
		for _, a := range anims {
			samplers := make([]map[string]any, 0, len(a.channels))
			channels := make([]map[string]any, 0, len(a.channels))
			for _, ch := range a.channels {
				tAcc := addFloatAcc(ch.times, "SCALAR", 1, true)
				typ, comps := "VEC3", 3
				switch ch.path {
				case "rotation":
					typ, comps = "VEC4", 4
				case "weights":
					typ, comps = "SCALAR", 1
				}
				vAcc := addFloatAcc(ch.values, typ, comps, false)
				interp := ch.interpolation
				if interp == "" {
					interp = "LINEAR"
				}
				samplers = append(samplers, map[string]any{
					"input":         tAcc,
					"output":        vAcc,
					"interpolation": interp,
				})
				channels = append(channels, map[string]any{
					"sampler": len(samplers) - 1,
					"target": map[string]any{
						"node": ch.node,
						"path": ch.path,
					},
				})
			}
			animObj := map[string]any{
				"samplers": samplers,
				"channels": channels,
			}
			if a.name != "" {
				animObj["name"] = a.name
			}
			outAnims = append(outAnims, animObj)
		}
		doc["animations"] = outAnims
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test glb json: %v", err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func amergeMakeBaseAndSources(t *testing.T) ([]byte, []AnimMergeSource) {
	t.Helper()

	baseGLB := amergeBuildTestGLB(t, []string{"Hips", "Spine", "Head"}, true, []amergeTestAnim{
		{
			name: "idle",
			channels: []amergeTestChan{
				{
					node:   0,
					path:   "translation",
					times:  []float32{0, 1.0},
					values: []float32{0, 0, 0, 0, 0.05, 0},
				},
			},
		},
	})

	walkGLB := amergeBuildTestGLB(t, []string{"Hips", "Spine", "Head"}, false, []amergeTestAnim{
		{
			name: "walk",
			channels: []amergeTestChan{
				{
					node:   0,
					path:   "translation",
					times:  []float32{0, 0.5, 1.0},
					values: []float32{0, 0, 0, 0, 0.1, 0.5, 0, 0, 1.0},
				},
				{
					node:   1,
					path:   "rotation",
					times:  []float32{0, 1.0},
					values: []float32{0, 0, 0, 1, 0, 0.1, 0, 0.9949874},
				},
			},
		},
	})

	runGLB := amergeBuildTestGLB(t, []string{"mixamorig:Hips", "Armature|Head"}, false, []amergeTestAnim{
		{
			name: "mixamo.com",
			channels: []amergeTestChan{
				{
					node:   0,
					path:   "translation",
					times:  []float32{0, 0.6},
					values: []float32{0, 0, 0, 0, 0.2, 2.0},
				},
				{
					node:   1,
					path:   "rotation",
					times:  []float32{0, 0.6},
					values: []float32{0, 0, 0, 1, 0.1, 0, 0, 0.9949874},
				},
			},
		},
	})

	sources := []AnimMergeSource{
		{Name: "walk.glb", GLB: walkGLB},
		{Name: "run.glb", GLB: runGLB},
	}
	return baseGLB, sources
}

func TestAnimMergeBasicAndPrefixMapping(t *testing.T) {
	baseGLB, sources := amergeMakeBaseAndSources(t)

	outGLB, rep, err := MergeGLBAnimations(baseGLB, sources, AnimMergeOptions{
		BaseFile:      "hero_base.glb",
		KeepBaseClips: true,
	})
	if err != nil {
		t.Fatalf("MergeGLBAnimations: %v", err)
	}

	if rep.BaseFile != "hero_base.glb" {
		t.Fatalf("BaseFile = %q, want hero_base.glb", rep.BaseFile)
	}
	if rep.BaseClipsKept != 1 || rep.ClipsAdded != 2 || rep.TotalClips != 3 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	if rep.ChannelsMapped != 4 || rep.ChannelsSkipped != 0 {
		t.Fatalf("unexpected channel counts: mapped=%d skipped=%d", rep.ChannelsMapped, rep.ChannelsSkipped)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("output animations = %d, want 3", len(doc.Animations))
	}
	wantNames := []string{"idle", "walk", "run"}
	for i, want := range wantNames {
		if doc.Animations[i].Name != want {
			t.Fatalf("animation[%d].Name = %q, want %q", i, doc.Animations[i].Name, want)
		}
		if rep.Clips[i].Name != want {
			t.Fatalf("report.Clips[%d].Name = %q, want %q", i, rep.Clips[i].Name, want)
		}
	}

	// Verify mixamorig:Hips mapped to base node 0 ("Hips") and Armature|Head mapped to base node 2 ("Head").
	runAnim := doc.Animations[2]
	if len(runAnim.Channels) != 2 {
		t.Fatalf("run channels = %d, want 2", len(runAnim.Channels))
	}
	if runAnim.Channels[0].TargetNode != 0 || doc.Nodes[runAnim.Channels[0].TargetNode].Name != "Hips" {
		t.Fatalf("run channel[0] target = %d (%q), want 0 (Hips)",
			runAnim.Channels[0].TargetNode, doc.Nodes[runAnim.Channels[0].TargetNode].Name)
	}
	if runAnim.Channels[1].TargetNode != 2 || doc.Nodes[runAnim.Channels[1].TargetNode].Name != "Head" {
		t.Fatalf("run channel[1] target = %d (%q), want 2 (Head)",
			runAnim.Channels[1].TargetNode, doc.Nodes[runAnim.Channels[1].TargetNode].Name)
	}

	// Verify base meshes and skins remain intact.
	if len(doc.Meshes) != 1 || doc.Meshes[0].Name != "HeroBody" {
		t.Fatalf("expected original mesh HeroBody intact, got %d mesh(es)", len(doc.Meshes))
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 3 {
		t.Fatalf("expected original skin with 3 joints intact, got %+v", doc.Skins)
	}
}

func TestAnimMergeDropBaseClips(t *testing.T) {
	baseGLB, sources := amergeMakeBaseAndSources(t)

	outGLB, rep, err := MergeGLBAnimations(baseGLB, sources, AnimMergeOptions{
		BaseFile:      "hero_base.glb",
		KeepBaseClips: false,
	})
	if err != nil {
		t.Fatalf("MergeGLBAnimations(KeepBaseClips=false): %v", err)
	}
	if rep.BaseClipsKept != 0 || rep.ClipsAdded != 2 || rep.TotalClips != 2 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("animations = %d, want 2", len(doc.Animations))
	}
	if doc.Animations[0].Name != "walk" || doc.Animations[1].Name != "run" {
		t.Fatalf("clip names = [%q, %q], want [walk, run]", doc.Animations[0].Name, doc.Animations[1].Name)
	}
}

func TestAnimMergeRenameFromFileAndCollisions(t *testing.T) {
	baseGLB, _ := amergeMakeBaseAndSources(t)

	clipA := amergeBuildTestGLB(t, []string{"Hips"}, false, []amergeTestAnim{
		{
			name: "CustomAction",
			channels: []amergeTestChan{
				{node: 0, path: "translation", times: []float32{0, 0.5}, values: []float32{0, 0, 0, 1, 0, 0}},
			},
		},
	})
	clipB := amergeBuildTestGLB(t, []string{"Hips"}, false, []amergeTestAnim{
		{
			name: "idle", // collides with base clip "idle"
			channels: []amergeTestChan{
				{node: 0, path: "translation", times: []float32{0, 0.5}, values: []float32{0, 0, 0, 0, 1, 0}},
			},
		},
	})

	// RenameFromFile=true should rename single-clip sources after their filename stems.
	outGLB, rep, err := MergeGLBAnimations(baseGLB, []AnimMergeSource{
		{Name: "/tmp/anims/hero_dash.glb", GLB: clipA},
		{Name: "/tmp/anims/hero_dash.glb", GLB: clipB},
	}, AnimMergeOptions{
		BaseFile:       "hero_base.glb",
		KeepBaseClips:  true,
		RenameFromFile: true,
	})
	if err != nil {
		t.Fatalf("MergeGLBAnimations(RenameFromFile=true): %v", err)
	}
	if rep.TotalClips != 3 {
		t.Fatalf("totalClips = %d, want 3", rep.TotalClips)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	want := []string{"idle", "hero_dash", "hero_dash_2"}
	for i, w := range want {
		if doc.Animations[i].Name != w {
			t.Fatalf("animation[%d].Name = %q, want %q", i, doc.Animations[i].Name, w)
		}
	}
}

func TestAnimMergeUnmappedBonesSkipped(t *testing.T) {
	baseGLB, _ := amergeMakeBaseAndSources(t)

	srcWithExtraBone := amergeBuildTestGLB(t, []string{"Hips", "ExtraTailBone"}, false, []amergeTestAnim{
		{
			name: "tail_wag",
			channels: []amergeTestChan{
				{node: 0, path: "translation", times: []float32{0, 0.5}, values: []float32{0, 0, 0, 0, 0.1, 0}},
				{node: 1, path: "rotation", times: []float32{0, 0.5}, values: []float32{0, 0, 0, 1, 0, 0.2, 0, 0.9797959}},
			},
		},
	})

	outGLB, rep, err := MergeGLBAnimations(baseGLB, []AnimMergeSource{
		{Name: "tail_wag.glb", GLB: srcWithExtraBone},
	}, AnimMergeOptions{
		BaseFile:      "hero_base.glb",
		KeepBaseClips: true,
	})
	if err != nil {
		t.Fatalf("MergeGLBAnimations with unmapped bone: %v", err)
	}
	if rep.ChannelsMapped != 1 || rep.ChannelsSkipped != 1 {
		t.Fatalf("got mapped=%d skipped=%d, want mapped=1 skipped=1", rep.ChannelsMapped, rep.ChannelsSkipped)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 2 || len(doc.Animations[1].Channels) != 1 {
		t.Fatalf("expected 2 animations with 1 mapped channel on tail_wag, got %d anims", len(doc.Animations))
	}
}

func TestAnimMergeDeterministic(t *testing.T) {
	baseGLB, sources := amergeMakeBaseAndSources(t)
	opts := AnimMergeOptions{
		BaseFile:      "hero_base.glb",
		KeepBaseClips: true,
	}

	out1, _, err := MergeGLBAnimations(baseGLB, sources, opts)
	if err != nil {
		t.Fatalf("first merge: %v", err)
	}
	out2, _, err := MergeGLBAnimations(baseGLB, sources, opts)
	if err != nil {
		t.Fatalf("second merge: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("MergeGLBAnimations is not byte-deterministic (len %d vs %d)", len(out1), len(out2))
	}
}
