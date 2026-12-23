package authorbuild

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AlembicApplication is the _ai_Application metadata of the archives Kiln writes.
const AlembicApplication = "Kiln"

// AlembicExportOptions configures ExportAlembic.
type AlembicExportOptions struct {
	// Clip names the embedded clip to sample, the only one when empty (failing when there are several); a model without clips writes its rest pose as one frame.
	Clip string
	FPS  int
	// Space is object, each mesh in its node's space under an Xform carrying the node's world matrix, or world, every mesh in world space under an identity Xform.
	Space string
	// Pose, when set, poses the scene at t seconds in place of an embedded clip, sampled from 0 to Duration seconds.
	Pose     func(t float64)
	Duration float64
	// Static writes the scene as it stands as one frame, sampling nothing.
	Static bool
}

// AlembicExportReport summarizes an ExportAlembic run.
type AlembicExportReport struct {
	Clip      string  `json:"clip,omitempty"`
	Space     string  `json:"space"`
	Meshes    int     `json:"meshes"`
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	Frames    int     `json:"frames"`
	FPS       int     `json:"fps"`
	Duration  float64 `json:"duration"`
}

// ExportAlembic samples b as ExportMeshCache does, at every frame from 0 to the clip's end at o.FPS, into an Alembic archive: an Xform and a PolyMesh for each mesh part, in Built.Drawables then part order, whose P at every frame holds the positions a PC2 export of the same options writes for that part (Kiln's axes, Y up, in metres). Each PolyMesh carries its texture coordinates and, when the part has normals, its posed normals, or smooth normals recomputed from the deformed positions when the posed ones are not in the part's space.
func ExportAlembic(b *scenemodel.Built, o AlembicExportOptions) ([]byte, AlembicExportReport, error) {
	if b == nil {
		return nil, AlembicExportReport{}, errors.New("alembic: nil built scene")
	}
	if o.FPS < 1 || o.FPS > 240 {
		return nil, AlembicExportReport{}, fmt.Errorf("alembic: fps must be between 1 and 240, got %d", o.FPS)
	}
	space, err := parseBuildModChoice("space", o.Space, "object", "world")
	if err != nil {
		return nil, AlembicExportReport{}, fmt.Errorf("alembic: %w", err)
	}
	world := space == "world"
	parts, total := meshCacheParts(b)
	if total == 0 {
		return nil, AlembicExportReport{}, errors.New("alembic: model has no mesh vertices")
	}
	rep := AlembicExportReport{Space: space, Meshes: len(parts), Vertices: total, FPS: o.FPS}
	pose := o.Pose
	switch {
	case o.Static:
	case pose != nil:
		if math.IsNaN(o.Duration) || math.IsInf(o.Duration, 0) || o.Duration < 0 {
			return nil, AlembicExportReport{}, fmt.Errorf("alembic: duration must be finite and >= 0, got %g", o.Duration)
		}
		rep.Duration = o.Duration
	default:
		poser, err := sceneclothproxy.NewClipPoser(b, strings.TrimSpace(o.Clip))
		if err != nil {
			return nil, AlembicExportReport{}, fmt.Errorf("alembic: %w", err)
		}
		if poser != nil {
			defer poser.Restore()
			pose, rep.Clip, rep.Duration = poser.Pose, poser.Name, poser.Duration
		}
	}
	frames := 1
	if pose != nil {
		frames = int(math.Round(rep.Duration*float64(o.FPS))) + 1
	}
	rep.Frames = frames

	type sampled struct {
		xf     *alembic.Xform
		mesh   *alembic.PolyMesh
		smooth *meshCacheNormals
	}
	out := make([]sampled, len(parts))
	perDrawable := map[*scenemodel.Drawable]int{}
	for _, pt := range parts {
		perDrawable[pt.d]++
	}
	taken := map[string]bool{}
	for i, pt := range parts {
		m := &pt.d.Parts[pt.pi].Mesh
		name := strings.ReplaceAll(pt.d.Object, "/", "_")
		if name == "" {
			name = "mesh"
		}
		if perDrawable[pt.d] > 1 {
			name = fmt.Sprintf("%s_part%d", name, pt.pi)
		}
		name = uniqueName(name, taken)
		taken[name] = true
		pm := &alembic.PolyMesh{Name: name + "Shape", Triangles: authormorph.ClothBakeTriIndices(m), P: make([][][3]float32, frames)}
		rep.Triangles += len(pm.Triangles) / 3
		if len(m.UVs) == pt.n {
			pm.UV = make([][2]float32, pt.n)
			for v, uv := range m.UVs {
				pm.UV[v] = [2]float32{uv.X, uv.Y}
			}
		}
		s := sampled{xf: &alembic.Xform{Name: name, Matrices: make([][16]float64, frames), Meshes: []*alembic.PolyMesh{pm}}, mesh: pm}
		if len(m.Normals) == pt.n {
			pm.N = make([][][3]float32, frames)
			rest := make([][3]float64, pt.n)
			for v, p := range m.Positions {
				rest[v] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			}
			s.smooth = newMeshCacheNormals(m, rest)
		}
		out[i] = s
	}

	for f := range frames {
		if pose != nil {
			pose(float64(f) / float64(o.FPS))
		}
		for i, pt := range parts {
			s := out[i]
			pos, normals := meshCachePosed(pt, world)
			ps := make([][3]float32, pt.n)
			for v, q := range pos {
				ps[v] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
			}
			s.mesh.P[f] = ps
			if s.smooth != nil {
				ns := make([][3]float32, pt.n)
				if normals != nil {
					for v, n := range normals {
						ns[v] = [3]float32{n.X, n.Y, n.Z}
					}
				} else {
					for v, n := range s.smooth.of(pos) {
						ns[v] = [3]float32{float32(n[0]), float32(n[1]), float32(n[2])}
					}
				}
				s.mesh.N[f] = ns
			}
			s.xf.Matrices[f] = [16]float64{0: 1, 5: 1, 10: 1, 15: 1}
			if !world {
				for k, v := range pt.d.Node.WorldMatrix() {
					s.xf.Matrices[f][k] = float64(v)
				}
			}
		}
	}

	a := &alembic.Archive{Application: AlembicApplication, Frames: frames, FPS: float64(o.FPS)}
	for _, s := range out {
		a.Xforms = append(a.Xforms, s.xf)
	}
	data, err := alembic.Encode(a)
	if err != nil {
		return nil, AlembicExportReport{}, err
	}
	return data, rep, nil
}

// Unreal's groom attributes. Epic's Alembic for Grooms specification could not be fetched, so the names, types, scopes and the version 1.5 are inferred from CUE4Parse's open-source groom writer (FabianFG/CUE4Parse, CUE4Parse-Natives/Alembic/Groom.cpp), whose layout EncodeHairGroom follows, and from the attribute names Unreal's HairAttributes.cpp declares.
const (
	groomVersionMajor = 1
	groomVersionMinor = 5
)

// EncodeHairGroom writes g as a static Alembic groom: a root Xform named name carrying groom_version_major and groom_version_minor, and under it the Xform <name>_Group_0_Strands holding a Curves of linear strands with a width per point, groom_group_id 0, groom_guide 0 and a groom_root_uv per strand, plus <name>_Group_0_Guides, with groom_guide 1, when g has guides. Positions are Kiln's, Y up in metres, so Unreal imports it at scale 100.
func EncodeHairGroom(g *scenescatter.HairGroom, name string) ([]byte, error) {
	if g == nil || len(g.Strands) == 0 {
		return nil, errors.New("alembic: the groom has no strands")
	}
	name = strings.ReplaceAll(name, "/", "_")
	if name == "" {
		name = "Groom"
	}
	ident := [][16]float64{{0: 1, 5: 1, 10: 1, 15: 1}}
	root := &alembic.Xform{
		Name:     name,
		Matrices: ident,
		Params: []alembic.Param{
			{Name: "groom_version_major", Scope: alembic.ScopeConstant, Int16: []int16{groomVersionMajor}},
			{Name: "groom_version_minor", Scope: alembic.ScopeConstant, Int16: []int16{groomVersionMinor}},
		},
	}
	group := func(strands []scenescatter.HairStrand, guide int32, suffix string) {
		c := &alembic.Curves{
			Name: "Curves",
			Params: []alembic.Param{
				{Name: "groom_group_id", Scope: alembic.ScopeConstant, Int32: []int32{0}},
				{Name: "groom_guide", Scope: alembic.ScopeConstant, Int32: []int32{guide}},
				{Name: "groom_root_uv", Scope: alembic.ScopeUniform, V2f: make([][2]float32, len(strands))},
			},
		}
		for i, s := range strands {
			c.Counts = append(c.Counts, int32(len(s.Points)))
			for k, p := range s.Points {
				c.P = append(c.P, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
				c.Widths = append(c.Widths, float32(s.Widths[k]))
			}
			c.Params[2].V2f[i] = [2]float32{float32(s.RootUV[0]), float32(s.RootUV[1])}
		}
		root.Xforms = append(root.Xforms, &alembic.Xform{Name: name + "_Group_0_" + suffix, Matrices: ident, Curves: []*alembic.Curves{c}})
	}
	group(g.Strands, 0, "Strands")
	if len(g.Guides) > 0 {
		group(g.Guides, 1, "Guides")
	}
	return alembic.Encode(&alembic.Archive{Application: AlembicApplication, Frames: 1, Xforms: []*alembic.Xform{root}})
}
