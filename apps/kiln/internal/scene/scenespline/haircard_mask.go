package scenespline

import (
	"errors"
	"fmt"
	"maps"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ExportHairGLB exports a BuildHairCards or BuildFurShells scene as a GLB with the shader masks the builders keep in each part's vertex colours moved to HairMaskAttribute and no COLOR_0. glTF multiplies COLOR_0 into the base colour, so writing masks there renders the roots black and tints each strand in any standard viewer or importer; an underscore-prefixed attribute is ignored by loaders that do not know it. sc is not modified.
func ExportHairGLB(sc *sceneclothedit1.Scene) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, errors.New("scene: nil hair scene")
	}
	stripped := *sc.Built
	stripped.Drawables = make([]*scenemodel.Drawable, len(sc.Built.Drawables))
	for di, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		dc := *d
		dc.Parts = make([]scenemodel.Part, len(d.Parts))
		for pi, p := range d.Parts {
			m := p.VertexColors
			if len(m) != len(p.Mesh.Positions) {
				m = p.Mesh.LinearColors
			}
			if len(m) != len(p.Mesh.Positions) {
				return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: hair part %d of %q has %d mask values for %d vertices", pi, d.Object, len(m), len(p.Mesh.Positions))
			}
			mask := make([]float32, 0, 3*len(m))
			for _, v := range m {
				mask = append(mask, v.X, v.Y, v.Z)
			}
			p.VertexColors = nil
			p.Mesh.LinearColors = nil
			p.Mesh.Colors = nil
			p.Mesh.Custom = maps.Clone(p.Mesh.Custom)
			if p.Mesh.Custom == nil {
				p.Mesh.Custom = map[string]render3d.VertexAttribute{}
			}
			p.Mesh.Custom[scenescatter.HairMaskAttribute] = render3d.VertexAttribute{Format: render3d.VertexAttributeFloat, Components: 3, Data: mask}
			dc.Parts[pi] = p
		}
		stripped.Drawables[di] = &dc
	}
	return sceneexportglb.ExportGLB(&stripped, nil)
}
