package scenenavmesh

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NavMeshStyle draws a navmesh overlay in one material: Name names it (default "navmesh") and Color, when set, is its sRGB colour (default the first region colour).
type NavMeshStyle struct {
	Name  string
	Color *[3]float64
}

// BuildNavMeshScene builds a visual Scene from nm with polygons lifted along +Y by lift metres and tinted translucent cyan per region, or per area on a mesh built with areas.
func BuildNavMeshScene(nm *scenescatter.NavMeshData, lift float64) (*sceneclothedit1.Scene, error) {
	return buildNavMeshScene(nm, lift, nil)
}

// BuildNavMeshSceneStyled is BuildNavMeshScene with every polygon in the one material style describes rather than one per region or area.
func BuildNavMeshSceneStyled(nm *scenescatter.NavMeshData, lift float64, style NavMeshStyle) (*sceneclothedit1.Scene, error) {
	return buildNavMeshScene(nm, lift, &style)
}

func buildNavMeshScene(nm *scenescatter.NavMeshData, lift float64, style *NavMeshStyle) (*sceneclothedit1.Scene, error) {
	if nm == nil {
		return nil, errors.New("scene: nil navmesh")
	}
	if len(nm.Polys) == 0 {
		return nil, errors.New("scene: navmesh has no walkable polygons to export")
	}

	// Group polygons by region ID, or by area.
	regionPolys := make([][]int, len(nm.Regions))
	if len(nm.Areas) > 0 {
		regionPolys = make([][]int, len(nm.Areas))
	}
	if style != nil {
		regionPolys = make([][]int, 1)
	}
	for pi, p := range nm.Polys {
		g := p.RegionID
		switch {
		case style != nil:
			g = 0
		case len(nm.Areas) > 0:
			g = slices.IndexFunc(nm.Areas, func(a scenescatter.NavArea) bool { return a.Name == p.AreaType })
		}
		if g >= 0 && g < len(regionPolys) {
			regionPolys[g] = append(regionPolys[g], pi)
		}
	}

	parts := make([]scenemodel.Part, 0, len(nm.Regions))
	matNames := make(map[uint32]string, len(nm.Regions))
	for rid, pIndices := range regionPolys {
		if len(pIndices) == 0 {
			continue
		}
		var positions []math3d.Vec3
		var normals []math3d.Vec3
		var indices []uint32

		for _, pi := range pIndices {
			poly := &nm.Polys[pi]
			if len(poly.Vertices) < 3 {
				continue
			}
			base := uint32(len(positions))
			nrm := math3d.Vec3{
				X: float32(poly.Normal[0]),
				Y: float32(poly.Normal[1]),
				Z: float32(poly.Normal[2]),
			}
			for _, vi := range poly.Vertices {
				v := nm.Vertices[vi]
				positions = append(positions, math3d.Vec3{
					X: float32(v[0]),
					Y: float32(v[1] + lift),
					Z: float32(v[2]),
				})
				normals = append(normals, nrm)
			}
			// Fan-triangulate the convex polygon.
			for k := 1; k+1 < len(poly.Vertices); k++ {
				indices = append(indices, base, base+uint32(k), base+uint32(k+1))
			}
		}
		if len(indices) == 0 {
			continue
		}

		c := scenescatter.NavRegionPalette[rid%len(scenescatter.NavRegionPalette)]
		matID := uint32(len(parts) + 1)
		matName := fmt.Sprintf("navmesh_region_%d", rid)
		switch {
		case style != nil:
			matName = "navmesh"
			if style.Name != "" {
				matName = style.Name
			}
			if style.Color != nil {
				c = *style.Color
			}
		case len(nm.Areas) > 0:
			matName = "navmesh_area_" + nm.Areas[rid].Name
			if ac, ok := scenescatter.NavAreaPalette[nm.Areas[rid].Name]; ok {
				c = ac
			}
		}
		matNames[matID] = matName
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: positions,
				Normals:   normals,
				Indices:   indices,
			},
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: matName,
				BaseColor: math3d.Vec4{
					X: float32(scenecore1.SrgbToLinear(c[0])),
					Y: float32(scenecore1.SrgbToLinear(c[1])),
					Z: float32(scenecore1.SrgbToLinear(c[2])),
					W: 0.55,
				},
				Roughness:   0.8,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		})
	}

	root := scene3d.NewNode("main")
	navNode := scene3d.NewNode("navmesh")
	if err := root.AddChild(navNode); err != nil {
		return nil, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"navmesh": navNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   navNode,
			Object: "navmesh",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	return &sceneclothedit1.Scene{
		Path:          "navmesh.glb",
		Built:         built,
		MaterialNames: matNames,
	}, nil
}

// EncodeNavMeshGLB encodes nm as a visual translucent-cyan .glb lifted along +Y by lift metres.
func EncodeNavMeshGLB(nm *scenescatter.NavMeshData, lift float64) ([]byte, error) {
	return encodeNavMeshGLB(nm, lift, nil)
}

// EncodeNavMeshGLBStyled is EncodeNavMeshGLB with every polygon in the one material style describes.
func EncodeNavMeshGLBStyled(nm *scenescatter.NavMeshData, lift float64, style NavMeshStyle) ([]byte, error) {
	return encodeNavMeshGLB(nm, lift, &style)
}

func encodeNavMeshGLB(nm *scenescatter.NavMeshData, lift float64, style *NavMeshStyle) ([]byte, error) {
	sc, err := buildNavMeshScene(nm, lift, style)
	if err != nil {
		return nil, err
	}
	return sceneexportglb.EncodeGLBFull(sc.Built, nil)
}
