package snowcover

// Material is a cover preset: its sRGB base color as #RRGGBB, its PBR roughness (never metallic), the depth it lies at by default, and the glTF sheen and subsurface lobes that give moss its fuzz and snow its glow.
type Material struct {
	Name      string
	Color     string
	Roughness float64
	Thickness float64
	// Sheen is the linear sheen color, zero for none, at SheenRoughness.
	Sheen          [3]float64
	SheenRoughness float64
	// Subsurface is the share of diffuse light that scatters under the surface, tinted by SubsurfaceColor and travelling SubsurfaceRadius metres.
	Subsurface       float64
	SubsurfaceColor  [3]float64
	SubsurfaceRadius float64
}

// Materials are the presets kiln snow -material names, the default first.
var Materials = []Material{
	{Name: "snow", Color: "#f2f5fa", Roughness: 0.7, Thickness: DefaultThickness, Subsurface: 0.35, SubsurfaceColor: [3]float64{0.8, 0.9, 1}, SubsurfaceRadius: 0.02},
	{Name: "moss", Color: "#50702e", Roughness: 0.95, Thickness: 0.015, Sheen: [3]float64{0.18, 0.26, 0.08}, SheenRoughness: 0.6},
	{Name: "sand", Color: "#cdb37e", Roughness: 0.9, Thickness: 0.03},
	{Name: "ash", Color: "#5b5854", Roughness: 1, Thickness: 0.01},
}

// MaterialNamed returns the preset called name.
func MaterialNamed(name string) (Material, bool) {
	for _, m := range Materials {
		if m.Name == name {
			return m, true
		}
	}
	return Material{}, false
}
