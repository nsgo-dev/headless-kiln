package impostorshader

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// WGSLFile names the octahedral impostor's WGSL shader.
const WGSLFile = "kiln_impostor.wgsl"

// The texture params the WGSL shader declares for the albedo, normal and depth atlases.
const (
	WGSLAlbedo = "impostor_albedo"
	WGSLNormal = "impostor_normal"
	WGSLDepth  = "impostor_depth"
)

// WGSLTextures returns the texture params the WGSL shader of an impostor baked with p samples: the albedo atlas, and the normal and depth atlases when p has them.
func WGSLTextures(p Params) []string {
	names := []string{WGSLAlbedo}
	if p.HasNormal {
		names = append(names, WGSLNormal)
	}
	if p.HasDepth {
		names = append(names, WGSLDepth)
	}
	return names
}

// NSGoMaterial returns the NSGo Game material file (pkg/resource/material.go of v0.7.0) drawing an impostor baked with p through the WGSL shader at shader, binding each of WGSLTextures(p) to its atlas in textures; every path is slash-separated from the project root. It draws both faces, filters linearly without mipmaps and clamps, as the atlases need. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func NSGoMaterial(p Params, shader string, textures map[string]string) ([]byte, error) {
	bound := map[string]resource.ShaderTexture{}
	for _, name := range WGSLTextures(p) {
		path, ok := textures[name]
		if !ok || path == "" {
			return nil, fmt.Errorf("impostorshader: the NSGo Game material needs the %s texture", name)
		}
		bound[name] = resource.ShaderTexture{Path: path}
	}
	repeat := false
	m := &resource.Material{
		Header:      resource.NewHeader(resource.KindMaterial),
		Name:        "Kiln octahedral impostor",
		Shader:      shader,
		DoubleSided: true,
		Filter:      "linear",
		Repeat:      &repeat,
		Params:      resource.ShaderParams{Textures: bound},
	}
	data, err := resource.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("impostorshader: NSGo Game material: %w", err)
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("impostorshader: the written NSGo Game material does not load: %w", err)
	}
	return data, nil
}

// LODScene names the models of an NSGo Game far-LOD scene, its paths slash-separated from the project root, with the impostor's bounding sphere Radius and the camera Distance in metres from the sphere's centre at which the card has fully taken over from the model.
type LODScene struct {
	Name     string
	Model    string
	Card     string
	Material string
	Radius   float64
	Distance float64
}

// LODObjectModel and LODObjectImpostor are the IDs of the scene's two objects.
const (
	LODObjectModel    = "model"
	LODObjectImpostor = "impostor"
)

// LODFadeShare is the share of the switch distance over which the model fades out as the card fades in.
const LODFadeShare = 0.1

// NSGoLODScene returns an NSGo Game scene (version 4) drawing s.Model up to s.Distance from the camera and the card s.Card through s.Material beyond it, both at the origin, crossing over the last LODFadeShare of the distance through each object's visibilityRange (sceneformat ObjectDoc.VisibilityRange, format.go:1214 of v0.7.0). With fade self the model dithers out over the band while the card dithers in over the same band. NSGo Game evaluates fade dependencies as it does self (render3d/visibility.go:174 of v0.7.0) and dithers every object with one threshold pattern, so two objects crossing over drop the same pixels; the WGSL shader inverts the threshold instead, so the two cover complementary pixels (https://github.com/nsgo-dev/nsgo-game/issues/4086).
func NSGoLODScene(s LODScene) (*sceneformat.SceneDoc, error) {
	if !(s.Distance > 0) || math.IsInf(s.Distance, 0) || !(s.Radius > 0) {
		return nil, fmt.Errorf("impostorshader: far-LOD scene: distance %v and radius %v must be positive", s.Distance, s.Radius)
	}
	end := float32(s.Distance)
	band := float32(s.Distance * LODFadeShare)
	return &sceneformat.SceneDoc{Version: 4, Name: s.Name, Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{
		{ID: LODObjectModel, Model: s.Model, VisibilityRange: &sceneformat.VisibilityRangeDoc{End: end, EndMargin: band, Fade: sceneformat.VisibilityFadeSelf}},
		// The card's vertices are only a quad the vertex stage replaces with one covering the bounding sphere, so its cull bounds grow by the sphere's diameter.
		{ID: LODObjectImpostor, Model: s.Card, Material: s.Material, CastShadow: sceneformat.CastShadowOff, ExtraCullMargin: float32(2 * s.Radius), VisibilityRange: &sceneformat.VisibilityRangeDoc{Begin: end - band, BeginMargin: band, Fade: sceneformat.VisibilityFadeSelf}},
	}}}}, nil
}
