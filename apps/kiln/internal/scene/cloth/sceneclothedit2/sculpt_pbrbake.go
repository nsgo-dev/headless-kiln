package sceneclothedit2

// HasAOSettings reports whether the sculpt document explicitly configured AO baking parameters (aoRadius, aoStrength, or any material's aoDarken).
func (f *SculptField) HasAOSettings() bool { return f.hasAOSettings }

// HasORMSettings reports whether the sculpt document explicitly configured ORM curvature modulation (curvatureRoughness).
func (f *SculptField) HasORMSettings() bool { return f.hasORMSettings }

// HasAODarken reports whether any material used by painting primitives sets a positive aoDarken factor.
func (f *SculptField) HasAODarken() bool {
	for _, m := range f.UsedMaterials() {
		if f.Materials[m].AoDarken > 0 {
			return true
		}
	}
	return false
}

// AORadius returns the SDF ambient-occlusion marching radius in metres: the authored aoRadius when set, else max(8% of the sculpt span, 4 voxels).
func (f *SculptField) AORadius() float64 {
	if f.aoRadius > 0 {
		return f.aoRadius
	}
	return max(0.08*f.span, 4*f.InternalVoxel)
}

// AOStrength returns the glTF occlusionTexture strength in [0, 1] (default 1).
func (f *SculptField) AOStrength() float64 {
	return f.aoStrength
}

// blendPBR returns the colorBlend-weighted roughness, metallic, aoDarken and curvatureRoughness from primitive weights w.
func (f *SculptField) BlendPBR(w []float64) (rough, metal, aoDarken, curvRough float64) {
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		s := &f.Materials[f.Prims[i].Mat]
		rough += wi * float64(s.Mat.Roughness)
		metal += wi * float64(s.Mat.Metallic)
		aoDarken += wi * s.AoDarken
		curvRough += wi * s.CurvRough
	}
	return rough, metal, aoDarken, curvRough
}
