package scenelighting

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PLYReport describes what ReadPLY read from a .ply file and what it left out.
type PLYReport struct {
	// Format is ascii, binary_little_endian or binary_big_endian.
	Format    string `json:"format"`
	Vertices  int    `json:"vertices"`
	Faces     int    `json:"faces"`
	Triangles int    `json:"triangles"`
	// Normals, Colors and UVs report the vertex attributes read; a file without normals is smooth-shaded with a 60 degree crease.
	Normals bool `json:"normals"`
	Colors  bool `json:"colors"`
	UVs     bool `json:"uvs"`
	// Ignored lists the elements and vertex properties the conversion left out, as element or element.property.
	Ignored []string `json:"ignored,omitempty"`
}

// ErrPLYPointCloud is returned, wrapped, for a .ply without faces: a point cloud or a Gaussian splat file, which has no surface to draw.
var ErrPLYPointCloud = errors.New("point cloud")

// plyAttr names the vertex properties ReadPLY understands, by the spellings exporters use.
var plyAttr = struct{ pos, normal, color, uv [][]string }{
	pos:    [][]string{{"x"}, {"y"}, {"z"}},
	normal: [][]string{{"nx", "normal_x"}, {"ny", "normal_y"}, {"nz", "normal_z"}},
	color:  [][]string{{"red", "r", "diffuse_red"}, {"green", "g", "diffuse_green"}, {"blue", "b", "diffuse_blue"}, {"alpha", "a", "diffuse_alpha"}},
	uv:     [][]string{{"s", "u", "texture_u", "texture_s"}, {"t", "v", "texture_v", "texture_t"}},
}

// plyIndex finds each of names' first present spelling in e, -1 where none is.
func plyIndex(e ply.Element, names [][]string) []int {
	out := make([]int, len(names))
	for i, alts := range names {
		out[i] = -1
		for _, n := range alts {
			if j := e.Prop(n); j >= 0 && !e.Props[j].List() {
				out[i] = j
				break
			}
		}
	}
	return out
}

func plyAll(idx []int, n int) bool {
	for _, i := range idx[:n] {
		if i < 0 {
			return false
		}
	}
	return true
}

// ConvertPLY converts a .ply mesh to a GLB, as ReadPLY reads it.
func ConvertPLY(data []byte) ([]byte, PLYReport, error) {
	b, rep, err := ReadPLY(data)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the .ply as GLB: %w", err)
	}
	return glb, rep, nil
}

// ReadPLY reads a PLY mesh, ASCII or binary, into a built scene of one drawable, object ply, in the file's own coordinates, read as metres with Y up. The vertex element gives positions and, where present, normals, colours (integer channels over their range, float channels 0 to 1, as sRGB) and texture coordinates (s/t or u/v); the face element's vertex_indices (or vertex_index) polygons are split into triangles, a concave one along its outline, and kept as the mesh's Faces. A file without faces is a point cloud and is refused with ErrPLYPointCloud.
func ReadPLY(data []byte) (*scenemodel.Built, PLYReport, error) {
	var rep PLYReport
	var (
		m          render3d.Mesh
		colors     []math3d.Vec4
		pos, nrm   []int
		col, uv    []int
		colorScale [4]float64
		faceProp   = -1
		badIndex   error
		corners    []uint32
		counts     []int
	)
	h, err := ply.Read(bytes.NewReader(data), func(e *ply.Element, i int, row *ply.Row) error {
		switch e.Name {
		case "vertex":
			if i == 0 {
				pos, nrm, col, uv = plyIndex(*e, plyAttr.pos), plyIndex(*e, plyAttr.normal), plyIndex(*e, plyAttr.color), plyIndex(*e, plyAttr.uv)
				if !plyAll(pos, 3) {
					return errors.New("scene: the .ply vertex element has no x, y and z")
				}
				rep.Normals, rep.Colors, rep.UVs = plyAll(nrm, 3), plyAll(col, 3), plyAll(uv, 2)
				for c := range 4 {
					colorScale[c] = 1
					if col[c] >= 0 && !e.Props[col[c]].Type.Float() {
						colorScale[c] = 1 / (math.Exp2(float64(8*e.Props[col[c]].Type.Size())) - 1)
					}
				}
				used := map[int]bool{pos[0]: true, pos[1]: true, pos[2]: true}
				read := func(ok bool, idx []int) {
					for _, j := range idx {
						if ok && j >= 0 {
							used[j] = true
						}
					}
				}
				read(rep.Normals, nrm)
				read(rep.Colors, col)
				read(rep.UVs, uv)
				for j, p := range e.Props {
					if !used[j] {
						rep.Ignored = append(rep.Ignored, "vertex."+p.Name)
					}
				}
				m.Positions = make([]math3d.Vec3, 0, e.Count)
			}
			v := row.Values
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(v[pos[0]]), Y: float32(v[pos[1]]), Z: float32(v[pos[2]])})
			if rep.Normals {
				m.Normals = append(m.Normals, math3d.Vec3{X: float32(v[nrm[0]]), Y: float32(v[nrm[1]]), Z: float32(v[nrm[2]])})
			}
			if rep.UVs {
				// PLY puts t = 0 at the bottom of the image, glTF puts v = 0 at the top.
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(v[uv[0]]), Y: float32(1 - v[uv[1]])})
			}
			if rep.Colors {
				c := math3d.Vec4{W: 1}
				ch := [3]*float32{&c.X, &c.Y, &c.Z}
				for k := range 3 {
					*ch[k] = float32(SRGBToLinear(scenecore1.Clamp01(v[col[k]] * colorScale[k])))
				}
				if col[3] >= 0 {
					c.W = float32(scenecore1.Clamp01(v[col[3]] * colorScale[3]))
				}
				colors = append(colors, c)
			}
		case "face":
			if i == 0 {
				faceProp = e.Prop("vertex_indices")
				if faceProp < 0 {
					faceProp = e.Prop("vertex_index")
				}
				if faceProp < 0 || !e.Props[faceProp].List() {
					return errors.New("scene: the .ply face element has no vertex_indices list")
				}
				for j, p := range e.Props {
					if j != faceProp {
						rep.Ignored = append(rep.Ignored, "face."+p.Name)
					}
				}
			}
			rep.Faces++
			l := row.Lists[faceProp]
			if len(l) < 3 {
				return nil
			}
			for _, f := range l {
				if f < 0 || int(f) >= len(m.Positions) || f != math.Trunc(f) {
					if badIndex == nil {
						badIndex = fmt.Errorf("scene: .ply face %d names vertex %v of %d", i, f, len(m.Positions))
					}
					f = 0
				}
				corners = append(corners, uint32(f))
			}
			counts = append(counts, len(l))
		default:
			if i == 0 {
				rep.Ignored = append(rep.Ignored, e.Name)
			}
		}
		return nil
	})
	rep.Format = h.Format.String()
	if err != nil {
		if strings.HasPrefix(err.Error(), "scene: ") {
			return nil, rep, err
		}
		return nil, rep, fmt.Errorf("scene: %w", err)
	}
	if badIndex != nil {
		return nil, rep, badIndex
	}
	if pos == nil {
		return nil, rep, errors.New("scene: the .ply has no vertex element")
	}
	var polys meshfaces.Builder
	for _, n := range counts {
		polys.Face(corners[:n], meshfaces.Positions(m.Positions))
		corners = corners[n:]
	}
	polys.Into(&m)
	rep.Vertices = len(m.Positions)
	rep.Triangles = len(m.Indices) / 3
	if rep.Triangles == 0 {
		if v, ok := h.Element("vertex"); ok && v.Prop("f_dc_0") >= 0 && v.Prop("opacity") >= 0 {
			return nil, rep, fmt.Errorf("scene: the .ply is a 3D Gaussian splat of %d splats and no faces, not a mesh (%w); kiln gsplat -mesh turns it into one", rep.Vertices, ErrPLYPointCloud)
		}
		return nil, rep, fmt.Errorf("scene: the .ply holds %d points and no faces, not a mesh (%w)", rep.Vertices, ErrPLYPointCloud)
	}
	if rep.Colors {
		m.LinearColors = colors
	}
	if !rep.Normals {
		// GenerateNormals splits vertices at creases and carries LinearColors and UVs with them.
		if err := m.GenerateNormals(true, math.Pi/3); err != nil {
			return nil, rep, fmt.Errorf("scene: .ply normals: %w", err)
		}
	}
	mat := scenemodel.Material{Name: "ply", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8, NormalScale: 1, OcclusionStrength: 1}
	part := scenemodel.Part{Mesh: m, Material: mat}
	if !rep.Colors {
		// The matte grey of sceneclothedit1.MatteWithoutMaterial: white burns out under any light.
		part.Material.BaseColor, part.Material.Roughness = math3d.Vec4{X: 0.4564, Y: 0.4564, Z: 0.4564, W: 1}, 0.7
	} else {
		part.VertexColors = part.Mesh.LinearColors
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ply")
	if err := root.AddChild(node); err != nil {
		return nil, rep, err
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"ply": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ply", Parts: []scenemodel.Part{part}}},
		Meshes:    1,
		Materials: 1,
	}
	return b, rep, nil
}

// PLYModelFS returns fsys with the .ply file name converted to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged.
func PLYModelFS(fsys fs.FS, name string) (fs.FS, string, *PLYReport, error) {
	if !strings.EqualFold(path.Ext(name), ".ply") {
		return fsys, name, nil, nil
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", nil, err
	}
	glb, rep, err := ConvertPLY(data)
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return scenelod.ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}
