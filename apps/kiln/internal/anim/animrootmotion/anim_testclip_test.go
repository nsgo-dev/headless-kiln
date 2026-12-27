package animrootmotion

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

type addpTestChannel struct {
	node   int
	path   string
	interp string
	times  []float32
	vals   []float32
}

type addpTestClip struct {
	name     string
	channels []addpTestChannel
	extras   map[string]any
}

func addpBuildTestGLB(t *testing.T, nodes []map[string]any, clips []addpTestClip) []byte {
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

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	animations := make([]map[string]any, 0, len(clips))
	for _, clip := range clips {
		samplers := make([]map[string]any, 0, len(clip.channels))
		channels := make([]map[string]any, 0, len(clip.channels))
		for _, ch := range clip.channels {
			tAcc := addFloatAcc(ch.times, "SCALAR", 1, true)
			typ, comps := "VEC3", 3
			switch ch.path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			vAcc := addFloatAcc(ch.vals, typ, comps, false)
			interp := ch.interp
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
				"target":  map[string]any{"node": ch.node, "path": ch.path},
			})
		}
		animations = append(animations, map[string]any{
			"name":     clip.name,
			"samplers": samplers,
			"channels": channels,
		})
		if clip.extras != nil {
			animations[len(animations)-1]["extras"] = clip.extras
		}
	}

	rootNodes := make([]int, len(nodes))
	for i := range nodes {
		rootNodes[i] = i
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": rootNodes},
		},
		"nodes": nodes,
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations":  animations,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func addpWriteTemp(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
