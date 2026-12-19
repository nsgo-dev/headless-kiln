package clitest1

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// glbLODLevels reads the LOD chains of the .glb at path: for every finest-level node, the triangles each of its levels draws, finest first, and under MSFT_lod its MSFT_screencoverage.
func GlbLODLevels(t *testing.T, path string) (tris map[string][]int, coverage map[string][]float64, msft bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		ExtensionsUsed []string `json:"extensionsUsed"`
		Nodes          []struct {
			Name       string `json:"name"`
			Mesh       *int   `json:"mesh"`
			Children   []int  `json:"children"`
			Extensions struct {
				MSFTLOD *struct {
					IDs []int `json:"ids"`
				} `json:"MSFT_lod"`
			} `json:"extensions"`
			Extras struct {
				Coverage []float64 `json:"MSFT_screencoverage"`
			} `json:"extras"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Indices int `json:"indices"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			Count int `json:"count"`
		} `json:"accessors"`
	}
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	meshTris := func(ni int) int {
		n := 0
		if m := doc.Nodes[ni].Mesh; m != nil {
			for _, p := range doc.Meshes[*m].Primitives {
				n += doc.Accessors[p.Indices].Count / 3
			}
		}
		return n
	}
	tris, coverage = map[string][]int{}, map[string][]float64{}
	msft = slices.Contains(doc.ExtensionsUsed, "MSFT_lod")
	if msft {
		for i, n := range doc.Nodes {
			if n.Extensions.MSFTLOD == nil {
				continue
			}
			levels := []int{meshTris(i)}
			for _, id := range n.Extensions.MSFTLOD.IDs {
				levels = append(levels, meshTris(id))
			}
			tris[n.Name], coverage[n.Name] = levels, n.Extras.Coverage
		}
		return tris, coverage, msft
	}
	byBase := map[string]map[int]int{}
	for i, n := range doc.Nodes {
		base, lv, ok := gltf.ParseLODNodeName(n.Name)
		if !ok || n.Mesh == nil {
			continue
		}
		if byBase[base] == nil {
			byBase[base] = map[int]int{}
		}
		byBase[base][lv] = meshTris(i)
	}
	for i, n := range doc.Nodes {
		if lv := byBase[n.Name]; lv != nil && n.Mesh != nil {
			lv[0] = meshTris(i)
		}
	}
	for base, lv := range byBase {
		levels := make([]int, len(lv))
		for k, n := range lv {
			if k < len(levels) {
				levels[k] = n
			}
		}
		tris[base] = levels
	}
	return tris, coverage, msft
}

func MustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
