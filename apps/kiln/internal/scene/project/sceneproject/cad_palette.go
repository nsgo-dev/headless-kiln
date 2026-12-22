package sceneproject

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// CADVertexAO controls the optional visibility bake. Zero distance uses the model diagonal and zero triangles keeps the original tessellation.
type CADVertexAO struct {
	Strength  float32
	Distance  float64
	Triangles int
	// Device traces the occlusion rays: cpu (bit-exact per GOARCH, the default when empty), gpu or auto, as sceneassembly.OpenAOTracer opens them.
	Device string
}

// PackCADPalette takes the rigid, identity-transformed parts of an unwrapped CAD build. It leaves the part scene intact for topology diagnostics and collision fitting, and returns the device that traced the vertex occlusion, empty without it.
func PackCADPalette(ctx context.Context, b *scenemodel.Built, name string, ao CADVertexAO) (*scenemodel.Built, rendercore.DeviceInfo, error) {
	var device rendercore.DeviceInfo
	type swatch struct{ base, orm color.NRGBA }
	var parts []scenemodel.Part
	var cells []int
	index := make(map[swatch]int)
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			m := p.Material
			c := m.BaseColor
			if c.W != 1 || m.Transmission != 0 || m.Clearcoat != 0 || m.Sheen.Color != [3]float32{} || m.Subsurface.Amount != 0 || m.Emissive != (math3d.Vec3{}) {
				return nil, rendercore.DeviceInfo{}, fmt.Errorf("material %q on %q needs more than opaque base colour, roughness and metallic", m.Name, d.Object)
			}
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				return nil, rendercore.DeviceInfo{}, fmt.Errorf("part %q has no UV charts", d.Object)
			}
			s := swatch{
				color.NRGBA{R: scenesculpt.LinearToSRGBByte(float64(c.X)), G: scenesculpt.LinearToSRGBByte(float64(c.Y)), B: scenesculpt.LinearToSRGBByte(float64(c.Z)), A: 255},
				color.NRGBA{R: 255, G: uint8(m.Roughness*255 + .5), B: uint8(m.Metallic*255 + .5), A: 255},
			}
			i, ok := index[s]
			if !ok {
				i = len(index)
				index[s] = i
			}
			cells = append(cells, i)
			parts = append(parts, p)
		}
	}
	const tile = 16
	if len(index) == 0 || len(index) > (4096/tile)*(4096/tile) {
		return nil, rendercore.DeviceInfo{}, fmt.Errorf("expected 1 to 65536 distinct swatches, got %d", len(index))
	}
	// Allocate power-of-two rows in input order. Keep each chart inside the central half of its swatch for bilinear and mip filtering.
	cols, rows := 1, 1
	for cols*rows < len(index) {
		if cols == rows {
			cols *= 2
		} else {
			rows *= 2
		}
	}
	rect := image.Rect(0, 0, cols*tile, rows*tile)
	base, orm := image.NewNRGBA(rect), image.NewNRGBA(rect)
	for s, i := range index {
		cell := image.Rect(0, 0, tile, tile).Add(image.Pt(i%cols*tile, i/cols*tile))
		draw.Draw(base, cell, image.NewUniform(s.base), image.Point{}, draw.Src)
		draw.Draw(orm, cell, image.NewUniform(s.orm), image.Point{}, draw.Src)
	}
	merged := scenelod.ConcatParts(parts)
	uvs := merged.Mesh.UVs
	for i, p := range parts {
		for j, v := range p.Mesh.UVs {
			uvs[j] = math3d.Vec2{X: (float32(cells[i]%cols) + .25 + .5*v.X) / float32(cols), Y: (float32(cells[i]/cols) + .25 + .5*v.Y) / float32(rows)}
		}
		uvs = uvs[len(p.Mesh.UVs):]
	}
	merged.Material = scenemodel.Material{
		Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 1, Metallic: 1,
		BaseColorTexture:         &scenemodel.Texture{Name: name + "_base", Image: base},
		MetallicRoughnessTexture: &scenemodel.Texture{Name: name + "_orm", Image: orm},
	}
	packed := sceneclothedit2.WrapSculptAsScene(name, []scenemodel.Part{merged}).Built
	if ao.Triangles > 0 && ao.Triangles < len(merged.Mesh.Indices)/3 {
		return nil, rendercore.DeviceInfo{}, fmt.Errorf("-ao-triangles %d is below the input's %d triangles", ao.Triangles, len(merged.Mesh.Indices)/3)
	}
	if ao.Strength > 0 {
		// Palette UVs overlap. Bake on the packed mesh so neighbouring parts shadow one another without changing the shared swatches.
		surfaces := CollectProjectParts(packed)
		bvh, _ := ProjectBVH(surfaces)
		if len(surfaces) != 1 || len(bvh.Tris) == 0 {
			return nil, rendercore.DeviceInfo{}, fmt.Errorf("vertex occlusion needs a nondegenerate opaque surface")
		}
		span := max(bvh.Diag, 1e-4)
		reach := ao.Distance
		if reach == 0 {
			reach = DelightAOReach * span
		}
		eps := min(1e-4*span, reach*.01)
		tracer, err := sceneassembly.OpenAOTracer(ao.Device, bvh)
		if err != nil {
			return nil, rendercore.DeviceInfo{}, err
		}
		defer tracer.Close()
		device = tracer.Device
		visibility, err := ProjectVertexAO(ctx, surfaces, tracer, reach, eps)
		if err != nil {
			return nil, rendercore.DeviceInfo{}, err
		}
		values := visibility[0]
		if ao.Triangles > len(merged.Mesh.Indices)/3 {
			values, err = refineCADVisibility(ctx, &surfaces[0].P.Mesh, tracer, values, reach, eps, ao.Triangles)
			if err != nil {
				return nil, rendercore.DeviceInfo{}, err
			}
		}
		colors := make([]math3d.Vec4, len(values))
		for i, visible := range values {
			value := 1 - ao.Strength*(1-visible)
			colors[i] = math3d.Vec4{X: value, Y: value, Z: value, W: 1}
		}
		surfaces[0].P.VertexColors = colors
	}
	return packed, device, nil
}
