package meshpo

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestPooltableClothIsNotCovered fails when the wood or metal of a table reaches the plane of the cloth over the playing surface, where it flickers with the cloth or hides it.
func TestPooltableClothIsNotCovered(t *testing.T) {
	for _, style := range []string{"classic", "snooker", "barbox", "modern", "carom", "pub", "tournament-snooker", "chrome-modern"} {
		path := filepath.Join(t.TempDir(), "table.glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "pooltable", "-style", style, "-balls=false", "-cues=false", "-rack=false", "-o", path}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", style, code, stderr.String())
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range [][2]float64{{0.31, 0.17}, {-0.73, 0.23}, {0.67, -0.29}, {-0.37, -0.31}} {
			cloth, other, name := math.Inf(-1), math.Inf(-1), ""
			for _, mesh := range doc.Meshes {
				for _, prim := range mesh.Primitives {
					material := doc.Materials[prim.Material].Name
					if strings.Contains(material, "ball") {
						continue // the lines of a snooker table lie on the cloth
					}
					y := topAt(prim.Positions, prim.Indices, at[0], at[1])
					switch {
					case strings.HasSuffix(material, "_felt"):
						cloth = max(cloth, y)
					case y > other:
						other, name = y, material
					}
				}
			}
			if math.IsInf(cloth, -1) || other > cloth-0.002 {
				t.Errorf("%s at %v: the cloth is at %.4f m and %s at %.4f m", style, at, cloth, name, other)
			}
		}
	}
}

// topAt returns the height of the highest triangle over the point x, z, or -Inf when there is none.
func topAt(pos []math3d.Vec3, idx []uint32, x, z float64) float64 {
	top := math.Inf(-1)
	for i := 0; i+2 < len(idx); i += 3 {
		a, b, c := pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]
		ax, az, bx, bz, cx, cz := float64(a.X), float64(a.Z), float64(b.X), float64(b.Z), float64(c.X), float64(c.Z)
		area := (bx-ax)*(cz-az) - (cx-ax)*(bz-az)
		if math.Abs(area) < 1e-12 {
			continue
		}
		u := ((bx-x)*(cz-z) - (cx-x)*(bz-z)) / area
		v := ((cx-x)*(az-z) - (ax-x)*(cz-z)) / area
		if w := 1 - u - v; u >= 0 && v >= 0 && w >= 0 {
			top = max(top, u*float64(a.Y)+v*float64(b.Y)+w*float64(c.Y))
		}
	}
	return top
}
