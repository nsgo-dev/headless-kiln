package scenecore2

// SpecularAAMaterial records whether specular anti-aliasing could pair a material's metallic-roughness image with its normal image, and why not when it could not.
type SpecularAAMaterial struct {
	Material int    `json:"material"`
	Name     string `json:"name,omitempty"`
	// Roughness and Normal are the image indices of the material's metallic-roughness and normal textures, -1 when it has none.
	Roughness int `json:"roughnessImage"`
	Normal    int `json:"normalImage"`
	// Reason is empty when the roughness image's mips were raised from the normal image.
	Reason string `json:"reason,omitempty"`
}

// SpecularAAPair is the normal image, and the normalTexture.scale it is shaded with, whose variance raises a metallic-roughness image's mips.
type SpecularAAPair struct {
	Normal int
	Scale  float64
}
