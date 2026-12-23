package scenecore4

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

var PointerProps = func() map[string]map[string]scenecore2.PointerProp {
	mat := map[string]scenecore2.PointerProp{
		"emissiveFactor":   {Path: []string{"emissiveFactor"}, Width: 3, Absent: []float64{0, 0, 0}},
		"emissiveStrength": {Path: []string{"extensions", scenecore2.ExtMaterialsEmissiveStrength, "emissiveStrength"}, Width: 1, Absent: []float64{1}, Ext: scenecore2.ExtMaterialsEmissiveStrength},
		"baseColorFactor":  {Path: []string{"pbrMetallicRoughness", "baseColorFactor"}, Width: 4, Absent: []float64{1, 1, 1, 1}},
		"metallicFactor":   {Path: []string{"pbrMetallicRoughness", "metallicFactor"}, Width: 1, Absent: []float64{1}},
		"roughnessFactor":  {Path: []string{"pbrMetallicRoughness", "roughnessFactor"}, Width: 1, Absent: []float64{1}},
		"alphaCutoff":      {Path: []string{"alphaCutoff"}, Width: 1, Absent: []float64{0.5}},
	}
	for prop, p := range map[string]scenecore2.PointerProp{
		"ior":                         {Path: []string{"ior"}, Width: 1, Absent: []float64{1.5}, Ext: scenecore2.ExtMaterialsIOR},
		"transmissionFactor":          {Path: []string{"transmissionFactor"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsTransmission},
		"clearcoatFactor":             {Path: []string{"clearcoatFactor"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsClearcoat},
		"clearcoatRoughnessFactor":    {Path: []string{"clearcoatRoughnessFactor"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsClearcoat},
		"sheenColorFactor":            {Path: []string{"sheenColorFactor"}, Width: 3, Absent: []float64{0, 0, 0}, Ext: scenecore2.ExtMaterialsSheen},
		"sheenRoughnessFactor":        {Path: []string{"sheenRoughnessFactor"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsSheen},
		"specularFactor":              {Path: []string{"specularFactor"}, Width: 1, Absent: []float64{1}, Ext: scenecore2.ExtMaterialsSpecular},
		"specularColorFactor":         {Path: []string{"specularColorFactor"}, Width: 3, Absent: []float64{1, 1, 1}, Ext: scenecore2.ExtMaterialsSpecular},
		"anisotropyStrength":          {Path: []string{"anisotropyStrength"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsAnisotropy},
		"anisotropyRotation":          {Path: []string{"anisotropyRotation"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsAnisotropy},
		"iridescenceFactor":           {Path: []string{"iridescenceFactor"}, Width: 1, Absent: []float64{0}, Ext: scenecore2.ExtMaterialsIridescence},
		"iridescenceIor":              {Path: []string{"iridescenceIor"}, Width: 1, Absent: []float64{1.3}, Ext: scenecore2.ExtMaterialsIridescence},
		"iridescenceThicknessMinimum": {Path: []string{"iridescenceThicknessMinimum"}, Width: 1, Absent: []float64{100}, Ext: scenecore2.ExtMaterialsIridescence},
		"iridescenceThicknessMaximum": {Path: []string{"iridescenceThicknessMaximum"}, Width: 1, Absent: []float64{400}, Ext: scenecore2.ExtMaterialsIridescence},
	} {
		p.Path = append([]string{"extensions", p.Ext}, p.Path...)
		mat[prop] = p
	}
	for tex, at := range scenecore2.PointerTextures {
		for prop, p := range map[string]scenecore2.PointerProp{
			"offset":   {Width: 2, Absent: []float64{0, 0}},
			"scale":    {Width: 2, Absent: []float64{1, 1}},
			"rotation": {Width: 1, Absent: []float64{0}},
		} {
			p.Path = append(slices.Clone(at), "extensions", scenecore2.ExtTextureTransform, prop)
			p.Ext = scenecore2.ExtTextureTransform
			p.Textured = tex
			mat[tex+"."+prop] = p
		}
	}
	return map[string]map[string]scenecore2.PointerProp{
		scenecore2.PointerMaterial: mat,
		scenecore2.PointerLight: {
			"intensity":           {Path: []string{"intensity"}, Width: 1, Absent: []float64{1}},
			"color":               {Path: []string{"color"}, Width: 3, Absent: []float64{1, 1, 1}},
			"range":               {Path: []string{"range"}, Width: 1},
			"spot.innerConeAngle": {Path: []string{"spot", "innerConeAngle"}, Width: 1, Absent: []float64{0}, ObjType: "spot"},
			"spot.outerConeAngle": {Path: []string{"spot", "outerConeAngle"}, Width: 1, Absent: []float64{math.Pi / 4}, ObjType: "spot"},
		},
		scenecore2.PointerCamera: {
			"yfov":  {Path: []string{"perspective", "yfov"}, Width: 1, ObjType: "perspective"},
			"znear": {Width: 1},
			"zfar":  {Width: 1},
			"xmag":  {Path: []string{"orthographic", "xmag"}, Width: 1, ObjType: "orthographic"},
			"ymag":  {Path: []string{"orthographic", "ymag"}, Width: 1, ObjType: "orthographic"},
		},
	}
}()

// PointerTrack is the keyed values of one target: Times in seconds, strictly increasing, and Width floats per time in Values.
type PointerTrack struct {
	Target scenecore2.PointerTarget
	// Interpolation is LINEAR or STEP.
	Interpolation string
	Times         []float32
	Values        []float32
}

// PointerAnimationReport describes what WritePointerAnimationGLB wrote.
type PointerAnimationReport struct {
	Clip     string                            `json:"clip"`
	Created  bool                              `json:"created"`
	Channels []scenecore2.PointerChannelReport `json:"channels"`
	// ExtensionsAdded are the extensions newly listed in extensionsUsed.
	ExtensionsAdded []string `json:"extensionsAdded,omitempty"`
	Warnings        []string `json:"warnings,omitempty"`
}
