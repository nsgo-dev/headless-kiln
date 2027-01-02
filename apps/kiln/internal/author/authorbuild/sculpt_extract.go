package authorbuild

import (
	"bytes"
	"context"
	"encoding/gob"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sculptkeep"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sculptSurfaces are the surfaces of a sculpt, extracted, smoothed and decimated, without anything of their colours and materials.
type sculptSurfaces struct {
	scenesculpt.SculptSurfaces
	Mesh render3d.Mesh
	// Tags are the surface tags of a sculpt with separate shells (scenefloristry.BuildSculptShellScene).
	Tags   []math3d.Vec4
	MeshID uint32
	// Edge is about how long an edge of the mesh is that ships (shippedEdge).
	Edge float64
	// name names the surfaces for what is measured on them, and is "" when nothing may be kept.
	name string
}

// keptTriangles is the most triangles of surfaces worth keeping: reading more back takes about as long as extracting them.
const keptTriangles = 1 << 20

// extractSculpt extracts the surfaces of field, doc's, and smooths and decimates them with o to ratio of their triangles or to target of them, or takes them from o.Kept when an earlier build made the same ones.
func extractSculpt(ctx context.Context, doc *scenesculpt.SculptDoc, field *sceneclothedit2.SculptField, o SculptOptions, device rendercore.DeviceInfo, ratio float64, target int) (*sculptSurfaces, error) {
	name := ""
	if o.Kept != nil {
		if shape, ok := sculptkeep.Shape(doc, field); ok {
			name = fmt.Sprintf("%s %d %x %d %s %s %s", shape, o.Smooth, ratio, target, device.Device, device.Backend, device.Adapter)
			if data, ok := o.Kept("surfaces").Kept(name); ok {
				s := &sculptSurfaces{name: name}
				if gob.NewDecoder(bytes.NewReader(data)).Decode(s) == nil {
					return s, nil
				}
			}
		}
	}
	s, err := newSculptSurfaces(ctx, doc.Name, field, o.Smooth, ratio, target)
	if err != nil || name == "" {
		return s, err
	}
	// A shell sampled at less than its resolution is warned of by what the field notes as it extracts.
	if field.Lowered() {
		return s, nil
	}
	s.name = name
	if len(s.Mesh.Indices)/3 <= keptTriangles {
		var data bytes.Buffer
		if gob.NewEncoder(&data).Encode(s) == nil {
			o.Kept("surfaces").Keep(name, data.Bytes())
		}
	}
	return s, nil
}

func newSculptSurfaces(ctx context.Context, name string, field *sceneclothedit2.SculptField, smooth int, ratio float64, target int) (*sculptSurfaces, error) {
	s := &sculptSurfaces{}
	var sc *sceneclothedit1.Scene
	var err error
	if field.HasShells() {
		if sc, s.SculptSurfaces, err = scenefloristry.BuildSculptShellSceneCtx(ctx, name, field, scenesculpt.SculptSurfaceOptions{Smooth: smooth, DecimateRatio: float32(ratio), TargetTriangles: target}); err != nil {
			return nil, err
		}
		s.Edge = shippedEdge(sc.Built, 0, 0)
	} else {
		mesh, _, ext, err := field.PolygonizeStatsCtx(ctx)
		if err != nil {
			return nil, err
		}
		mesh = scenefloristry.FillPockets(field, mesh)
		s.Extraction, s.SampledTriangles = ext, len(mesh.Indices)/3
		sc = sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{Mesh: mesh}})
		s.Edge = shippedEdge(sc.Built, ratio, target)
		// A sharp primitive's creases come out as split normals, which smoothing keeps; the surfaces of a sculpt with shells keep their creases the same way.
		var stray scenemeshops.Stray
		if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, sc.Built, scenemesh.MeshProcessOptions{DecimateRatio: float32(ratio), TargetTriangles: target, Organic: scenemesh.OrganicDeformOptions{SmoothIterations: smooth, KeepCreases: field.HasSharp()}, Simplify: scenemeshops.KeepParts(&stray)}); err != nil {
			return nil, err
		}
		scenefloristry.AddStray(&s.SculptSurfaces, 0, stray)
	}
	p := &sc.Built.Drawables[0].Parts[0]
	s.Mesh, s.Tags, s.MeshID = p.Mesh, p.VertexColors, p.MeshID
	return s, nil
}

// scene is the surfaces as the one part of a scene, with field's material, for the steps that follow.
func (s *sculptSurfaces) scene(name string, field *sceneclothedit2.SculptField) *sceneclothedit1.Scene {
	sc := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{{Mesh: s.Mesh, VertexColors: s.Tags, MeshID: s.MeshID, Material: field.BaseMaterial()}})
	sc.SculptShellCarrier = field.HasShells()
	return sc
}
