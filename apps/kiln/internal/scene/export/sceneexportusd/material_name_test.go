package sceneexportusd_test

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
)

// TestMaterialNameKeepsGeneratedLookingGLTFNames checks that a glTF material really named material_<n> keeps its name as a USD prim, even when n is its part's MaterialID, while an unnamed material still has none.
func TestMaterialNameKeepsGeneratedLookingGLTFNames(t *testing.T) {
	const n = 4
	var bin []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	var nodes, meshes, mats, roots []string
	for i := range n {
		nodes = append(nodes, fmt.Sprintf(`{"name":"n%d","mesh":%d,"translation":[%d,0,0]}`, i, i, 2*i))
		meshes = append(meshes, fmt.Sprintf(`{"primitives":[{"attributes":{"POSITION":0},"material":%d}]}`, i))
		roots = append(roots, strconv.Itoa(i))
		if i == n-1 {
			mats = append(mats, `{}`)
		} else {
			mats = append(mats, fmt.Sprintf(`{"name":"material_%d"}`, i))
		}
	}
	js := fmt.Sprintf(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[%s]}],"nodes":[%s],"meshes":[%s],"materials":[%s],`+
		`"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[1,1,0]}],"bufferViews":[{"buffer":0,"byteLength":36}],"buffers":[{"byteLength":36}]}`,
		strings.Join(roots, ","), strings.Join(nodes, ","), strings.Join(meshes, ","), strings.Join(mats, ","))
	sc, ds, err := sceneclothedit1.LoadBytes("_test.scene.yaml", scenecore8.WrapModelYAML("m", "m", "m.glb"), scenecore2.LoadOptions{
		FS:                fstest.MapFS{"m.glb": &fstest.MapFile{Data: scenecore1.PackGLB([]byte(js), bin)}},
		SkipAutoLightmaps: true,
	})
	if err != nil || sc.Built == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	got := map[string]string{}
	generated := false
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			src := p.SourceMaterialName()
			got[src] = sceneexportusd.MaterialName(p, nil)
			generated = generated || src == "material_"+strconv.FormatUint(uint64(p.MaterialID), 10)
		}
	}
	if !generated {
		t.Fatalf("no part's glTF material name matches its MaterialID, so the test does not cover the case: %v", got)
	}
	for i := range n - 1 {
		if name := fmt.Sprintf("material_%d", i); got[name] != name {
			t.Errorf("material %q: prim name %q, want %q", name, got[name], name)
		}
	}
	if v, ok := got[""]; !ok || v != "" {
		t.Errorf("unnamed material: prim name %q (found %v), want empty", v, ok)
	}
}
