package sceneexportusd

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The parts of a USD stage SolidOptions.USDLayers splits into sublayers, in the order the root layer lists them.
const (
	USDLayerGeometry  = "geometry"
	USDLayerMaterials = "materials"
)

// USDLayerParts lists the parts SolidOptions.USDLayers takes.
var USDLayerParts = []string{USDLayerGeometry, USDLayerMaterials}

// usdComposition is what the variant sets of a layer need: the drawables' indices, which pair them with each variant's scene; the variant names, the default first; the materials interned from the variants' scenes; the bindings a variant switches; and the LOD chain the lod variant set writes.
type UsdComposition struct {
	DrawIdx   map[*scenemodel.Drawable]int `json:"-" yaml:"-" xml:"-"`
	VarNames  []string
	VarMats   map[UsdVarMatKey]int `json:"-" yaml:"-" xml:"-"`
	Binds     []UsdVarBind         `json:"-" yaml:"-" xml:"-"`
	BindSeen  map[string]bool
	LodLevels int `json:"-" yaml:"-" xml:"-"`
	LodGeoms  []UsdLODGeom
}

type UsdVarMatKey struct {
	Variant int    `json:"-" yaml:"-" xml:"-"`
	Id      uint32 `json:"-" yaml:"-" xml:"-"`
}

// usdVarBind is a material binding a variant switches: the prim's path below the root, and its binding key (bindKey).
type UsdVarBind struct {
	Segs []string `json:"-" yaml:"-" xml:"-"`
	Key  []int    `json:"-" yaml:"-" xml:"-"`
}

// usdLODGeom is a mesh whose levels the lod variant set writes as the prim name under parent.
type UsdLODGeom struct {
	G            UsdGeom `json:"-" yaml:"-" xml:"-"`
	Parent, Name string
}

// usdSections are where the parts of a layer end in usdStage.buf: the metadata, the root prim's opening, its geometry and variant sets, and its Materials scope.
type UsdSections struct {
	Header, Body, Geometry, Materials int `json:"-" yaml:"-" xml:"-"`
}

// usdSwitches reports whether variant part vp draws another material than p, which it pairs with. Materials are told apart by the name the exporter gives them.
func UsdSwitches(p, vp *scenemodel.Part) bool {
	return p.MaterialExportName() != vp.MaterialExportName()
}

// usdLODLevels is the length of the longest LOD chain among g's parts, 1 when it has none or morph targets, whose levels carry none.
func UsdLODLevels(g UsdGeom) int {
	if g.D.MorphTargetNames() != nil {
		return 1
	}
	n := 1
	for _, pi := range g.Parts {
		n = max(n, len(g.D.Parts[pi].LODs))
	}
	return n
}

// usdOver is a prim a variant writes over, by name below its parent, with what the variant writes in it.
type UsdOver struct {
	Name   string     `json:"-" yaml:"-" xml:"-"`
	Kids   []*UsdOver `json:"-" yaml:"-" xml:"-"`
	Writes []func()
}

// at returns the prim segs names below o, adding the prims it lacks.
func (o *UsdOver) At(segs []string) *UsdOver {
	for _, seg := range segs {
		i := slices.IndexFunc(o.Kids, func(k *UsdOver) bool { return k.Name == seg })
		if i < 0 {
			i = len(o.Kids)
			o.Kids = append(o.Kids, &UsdOver{Name: seg})
		}
		o = o.Kids[i]
	}
	return o
}
