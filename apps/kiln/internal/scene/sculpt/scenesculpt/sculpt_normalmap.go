package scenesculpt

// SculptNormalMap reports the tangent-space normal map BakeSculptNormals baked from a sculpt's field.
type SculptNormalMap struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before the charts are dilated.
	Coverage float64 `json:"coverage"`
	// Cage is how far, in metres of sculpt space, each texel's search for the detailed surface reached along the mesh normal on either side.
	Cage float64 `json:"cage"`
	// Misses is how many covered texels found no surface along their search, and took the detailed surface's normal at the nearest point Newton steps reach instead.
	Misses int `json:"misses"`
	// Covered is how many texels a triangle covers.
	Covered int `json:"-"`
	// Layers is how finely the map samples each `layer: normal` detail layer on the surface it moves, in file order of its owner.
	Layers []SculptNormalLayer `json:"layers,omitempty"`
}

// SculptNormalLayer is how finely a baked normal map samples one `layer: normal` detail layer on the triangles it moves.
type SculptNormalLayer struct {
	// Path is the layer's field path, "primitives[i].detail[k]" or "groups[g].detail[k]"; a repeat's copies are measured together under the repeated primitive's path.
	Path string `json:"path"`
	// Finest is the wavelength of the layer's finest octave in metres of sculpt space, the smallest over a repeat's copies.
	Finest float64 `json:"finest"`
	// Texels is how many texels span Finest on the triangles the layer moves: the square root of their texel area over their area, times Finest. Below SculptNormalMinTexels the map aliases the layer into noise.
	Texels float64 `json:"texels"`
}

// SculptNormalMinTexels is how many texels a normal map needs across a normal layer's finest octave to carry it.
const SculptNormalMinTexels = 2

// sculptNormalBisections is how many times a texel's bracket around the surface is halved: 24 halvings of half a voxel place the hit far below any texel's size.
const SculptNormalBisections = 24
