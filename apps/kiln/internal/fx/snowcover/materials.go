package snowcover

// Material is a cover preset: its sRGB base color as #RRGGBB, its PBR roughness (never metallic) and the depth it lies at by default.
type Material struct {
	Name      string
	Color     string
	Roughness float64
	Thickness float64
}

// Materials are the presets kiln snow -material names, the default first.
var Materials = []Material{
	{Name: "snow", Color: "#f2f5fa", Roughness: 0.7, Thickness: DefaultThickness},
	{Name: "moss", Color: "#50702e", Roughness: 0.95, Thickness: 0.015},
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
