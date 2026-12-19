package scenelighting

import (
	"bytes"
	"errors"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
)

// plyQuadFile is a unit quad and a triangle above it, with byte colours and s/t, in format f.
func plyQuadFile(t *testing.T, f ply.Format, normals bool) []byte {
	t.Helper()
	verts := [][]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}}
	props := []ply.Property{{Name: "x", Type: ply.Float32}, {Name: "y", Type: ply.Float32}, {Name: "z", Type: ply.Float32}}
	if normals {
		props = append(props, ply.Property{Name: "nx", Type: ply.Float32}, ply.Property{Name: "ny", Type: ply.Float32}, ply.Property{Name: "nz", Type: ply.Float32})
	}
	props = append(props, ply.Property{Name: "red", Type: ply.Uint8}, ply.Property{Name: "green", Type: ply.Uint8}, ply.Property{Name: "blue", Type: ply.Uint8},
		ply.Property{Name: "s", Type: ply.Float32}, ply.Property{Name: "t", Type: ply.Float32}, ply.Property{Name: "confidence", Type: ply.Float32})
	h := ply.Header{Format: f, Elements: []ply.Element{
		{Name: "vertex", Count: len(verts), Props: props},
		{Name: "face", Count: 2, Props: []ply.Property{{Name: "vertex_indices", Type: ply.Int32, CountType: ply.Uint8}}},
	}}
	var buf bytes.Buffer
	err := ply.Write(&buf, h, func(e *ply.Element, i int, row *ply.Row) {
		if e.Name == "face" {
			row.Lists[0] = [][]float64{{0, 1, 2, 3}, {0, 4, 1}}[i]
			return
		}
		v := append([]float64(nil), verts[i]...)
		if normals {
			v = append(v, 0, 0, 1)
		}
		v = append(v, 255, 0, float64(i*50), verts[i][0], verts[i][1], 0.5)
		copy(row.Values, v)
	})
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadPLYMesh(t *testing.T) {
	for _, f := range []ply.Format{ply.ASCII, ply.BinaryLittleEndian, ply.BinaryBigEndian} {
		for _, normals := range []bool{false, true} {
			b, rep, err := ReadPLY(plyQuadFile(t, f, normals))
			if err != nil {
				t.Fatalf("%s normals=%t: %v", f, normals, err)
			}
			if rep.Format != f.String() || rep.Vertices != 5 || rep.Faces != 2 || rep.Triangles != 3 || rep.Normals != normals || !rep.Colors || !rep.UVs {
				t.Fatalf("%s: report = %+v", f, rep)
			}
			if len(rep.Ignored) != 1 || rep.Ignored[0] != "vertex.confidence" {
				t.Errorf("ignored = %v", rep.Ignored)
			}
			p := b.Drawables[0].Parts[0]
			n := len(p.Mesh.Positions)
			if len(p.Mesh.Normals) != n || len(p.VertexColors) != n || len(p.Mesh.UVs) != n || len(p.Mesh.Indices) != 9 {
				t.Fatalf("%s: mesh sizes pos %d normals %d colours %d uvs %d indices %d", f, n, len(p.Mesh.Normals), len(p.VertexColors), len(p.Mesh.UVs), len(p.Mesh.Indices))
			}
			for i, pos := range p.Mesh.Positions {
				c, uv := p.VertexColors[i], p.Mesh.UVs[i]
				if c.X != 1 || c.Y != 0 || uv.X != pos.X || math.Abs(float64(uv.Y-(1-pos.Y))) > 1e-6 {
					t.Fatalf("%s: vertex %v colour %v uv %v", f, pos, c, uv)
				}
			}
		}
	}
}

func TestConvertPLYLoads(t *testing.T) {
	fsys := fstest.MapFS{"quad.ply": {Data: plyQuadFile(t, ply.BinaryLittleEndian, false)}}
	sub, name, rep, err := PLYModelFS(fsys, "quad.ply")
	if err != nil || name != "quad.ply.glb" || rep == nil || rep.Triangles != 3 {
		t.Fatalf("name %q rep %+v err %v", name, rep, err)
	}
	sc, ds, err := sceneclothedit1.LoadBytes("w.scene.yaml", scenecore8.WrapModelYAML("w", "quad", name), scenecore2.LoadOptions{FS: sub, SkipAutoLightmaps: true})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	if got := len(sc.Built.Drawables); got != 1 {
		t.Fatalf("drawables = %d", got)
	}
}

func TestReadPLYPointClouds(t *testing.T) {
	cloud := "ply\nformat ascii 1.0\nelement vertex 2\nproperty float x\nproperty float y\nproperty float z\nend_header\n0 0 0\n1 1 1\n"
	_, _, err := ReadPLY([]byte(cloud))
	if !errors.Is(err, ErrPLYPointCloud) || !strings.Contains(err.Error(), "2 points and no faces") {
		t.Fatalf("point cloud: %v", err)
	}
	empty := strings.Replace(cloud, "end_header", "element face 0\nproperty list uchar int vertex_indices\nend_header", 1)
	if _, _, err := ReadPLY([]byte(empty)); !errors.Is(err, ErrPLYPointCloud) {
		t.Fatalf("no faces: %v", err)
	}
	splat := "ply\nformat ascii 1.0\nelement vertex 1\nproperty float x\nproperty float y\nproperty float z\nproperty float f_dc_0\nproperty float opacity\nend_header\n0 0 0 0.1 2\n"
	if _, _, err := ReadPLY([]byte(splat)); !errors.Is(err, ErrPLYPointCloud) || !strings.Contains(err.Error(), "kiln gsplat") {
		t.Fatalf("splat: %v", err)
	}
	bad := "ply\nformat ascii 1.0\nelement vertex 1\nproperty float x\nproperty float y\nproperty float z\nelement face 1\nproperty list uchar int vertex_indices\nend_header\n0 0 0\n3 0 1 2\n"
	if _, _, err := ReadPLY([]byte(bad)); err == nil || !strings.Contains(err.Error(), "names vertex 1 of 1") {
		t.Fatalf("bad index: %v", err)
	}
}
