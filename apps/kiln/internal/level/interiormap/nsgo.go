package interiormap

import (
	_ "embed"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// WGSL is the interior-mapping shader of NSGo Game's custom materials, which NSGoMaterial binds the atlas and its grid to.
//
//go:embed kiln_interior.wgsl
var WGSL string

// WGSLFile names the WGSL shader's file.
const WGSLFile = "kiln_interior.wgsl"

// The params the WGSL shader declares: the atlas texture, its grid, the room depth and the cell's width in pixels.
const (
	WGSLRooms = "interior_rooms"
	WGSLCols  = "interior_cols"
	WGSLRows  = "interior_rows"
	WGSLDepth = "interior_depth"
	WGSLCell  = "interior_cell"
)

// NSGoCellStride is how far along TEXCOORD_0.x NSGoModels moves a window per atlas cell: a window showing cell c spans u from 2c to 2c+1, so the shader reads the cell as floor(u / 2) without a window's right edge, u = 1, reaching the next cell.
const NSGoCellStride = 2

// NSGoMaterial returns the NSGo Game material file (pkg/resource/material.go of v0.7.0) drawing windows through the WGSL shader at shader with the atlas ar describes at atlas, both slash-separated from the project root. It filters linearly without mipmaps, which would blend neighbouring rooms, and clamps. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func NSGoMaterial(ar AtlasReport, shader, atlas string) ([]byte, error) {
	if ar.Cols < 1 || ar.Rows < 1 || ar.Cell < 1 || !(ar.Depth > 0) {
		return nil, fmt.Errorf("interiormap: NSGo Game material: atlas grid %dx%d of %d-pixel cells at depth %g", ar.Cols, ar.Rows, ar.Cell, ar.Depth)
	}
	repeat := false
	m := &resource.Material{
		Header: resource.NewHeader(resource.KindMaterial),
		Name:   "Kiln interior mapping",
		Shader: shader,
		Filter: "linear",
		Repeat: &repeat,
		Params: resource.ShaderParams{
			Scalars: map[string]float32{
				WGSLCols:  float32(ar.Cols),
				WGSLRows:  float32(ar.Rows),
				WGSLDepth: float32(ar.Depth),
				WGSLCell:  float32(ar.Cell),
			},
			Textures: map[string]resource.ShaderTexture{WGSLRooms: {Path: atlas}},
		},
	}
	data, err := resource.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("interiormap: NSGo Game material: %w", err)
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("interiormap: the written NSGo Game material does not load: %w", err)
	}
	return data, nil
}

// NSGoModels exports b, tagged by TagFacade, as the two models of the NSGo Game scene: shell, every part but the interior ones, and windows, only the interior parts, whose TEXCOORD_0.x is moved NSGoCellStride along per atlas cell. NSGo Game's scene objects replace every material of their model (sceneformat ObjectDoc.Material, format.go:1244 of v0.7.0) and its custom shaders read no TEXCOORD_1, so the windows draw from a model of their own with the cell in TEXCOORD_0. b is left as it was.
func NSGoModels(b *scenemodel.Built) (shell, windows []byte, err error) {
	orig := b.Drawables
	defer func() { b.Drawables = orig }()
	var shellD, winD []*scenemodel.Drawable
	for _, d := range orig {
		if d == nil {
			continue
		}
		var keep, wins []scenemodel.Part
		for _, p := range d.Parts {
			if p.Material.Name != InteriorMaterial || len(p.Mesh.UV2s) != len(p.Mesh.UVs) {
				keep = append(keep, p)
				continue
			}
			uvs := make([]math3d.Vec2, len(p.Mesh.UVs))
			for i, uv := range p.Mesh.UVs {
				uvs[i] = math3d.Vec2{X: uv.X + NSGoCellStride*p.Mesh.UV2s[i].X, Y: uv.Y}
			}
			p.Mesh.UVs = uvs
			wins = append(wins, p)
		}
		if len(keep) > 0 {
			sd := *d
			sd.Parts = keep
			shellD = append(shellD, &sd)
		}
		if len(wins) > 0 {
			wd := *d
			wd.Parts = wins
			winD = append(winD, &wd)
		}
	}
	if len(winD) == 0 {
		return nil, nil, fmt.Errorf("interiormap: no %s parts to export for NSGo Game", InteriorMaterial)
	}
	b.Drawables = shellD
	if shell, _, err = sceneexportglb.ExportGLB(b, nil); err != nil {
		return nil, nil, fmt.Errorf("interiormap: NSGo Game shell: %w", err)
	}
	b.Drawables = winD
	if windows, _, err = sceneexportglb.ExportGLB(b, nil); err != nil {
		return nil, nil, fmt.Errorf("interiormap: NSGo Game windows: %w", err)
	}
	return shell, windows, nil
}

// NSGoScene names the files of an NSGo Game facade scene, slash-separated from the project root.
type NSGoScene struct {
	Name     string
	Shell    string
	Windows  string
	Material string
}

// NSGoObjectShell and NSGoObjectWindows are the IDs of the scene's two objects.
const (
	NSGoObjectShell   = "facade"
	NSGoObjectWindows = "windows"
)

// NSGoSceneDoc returns an NSGo Game scene (version 4) drawing s.Shell as it is and s.Windows through s.Material, both at the origin as the tagged facade has them. The windows cast no shadow, as glass would not.
func NSGoSceneDoc(s NSGoScene) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: 4, Name: s.Name, Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{
		{ID: NSGoObjectShell, Model: s.Shell},
		{ID: NSGoObjectWindows, Model: s.Windows, Material: s.Material, CastShadow: sceneformat.CastShadowOff},
	}}}}
}

// Bounds returns the centre and radius of the bounding sphere of b's visible geometry's world box.
func Bounds(b *scenemodel.Built) ([3]float64, float64) {
	box := worldBounds(b)
	if box.Min.X > box.Max.X {
		return [3]float64{}, 0
	}
	c := box.Min.Add(box.Max).Scale(0.5)
	r := box.Max.Sub(box.Min).Len() / 2
	return [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}, float64(r)
}

// worldBounds is the world box of b's visible drawables, empty (Min above Max) when there are none.
func worldBounds(b *scenemodel.Built) math3d.AABB {
	inf := float32(math.Inf(1))
	box := math3d.AABB{Min: math3d.Vec3{X: inf, Y: inf, Z: inf}, Max: math3d.Vec3{X: -inf, Y: -inf, Z: -inf}}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !chainVisible(d) {
			continue
		}
		m := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, pos := range p.Mesh.Positions {
				w := m.TransformPoint(pos)
				box.Min = math3d.Vec3{X: min(box.Min.X, w.X), Y: min(box.Min.Y, w.Y), Z: min(box.Min.Z, w.Z)}
				box.Max = math3d.Vec3{X: max(box.Max.X, w.X), Y: max(box.Max.Y, w.Y), Z: max(box.Max.Z, w.Z)}
			}
		}
	}
	return box
}
