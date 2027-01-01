package authormeshchair

// appendVertexFrom copies vertex idx of src, with every attribute, to the end of sm and returns its index; both meshes carry the same attributes.
func (sm *SeamMesh) InternalAppendVertexFrom(src *SeamMesh, idx uint32) uint32 {
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, src.Positions[idx])
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, src.Normals[idx])
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = append(sm.Uvs, src.Uvs[idx])
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, src.Uv2s[idx])
	}
	if len(sm.Colors) > 0 {
		sm.Colors = append(sm.Colors, src.Colors[idx])
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = append(sm.LinearColors, src.LinearColors[idx])
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = append(sm.Tangents, src.Tangents[idx])
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = append(sm.VertexColors, src.VertexColors[idx])
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, src.Parts[idx])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, src.Skin.Joints[idx])
		sm.Skin.Weights = append(sm.Skin.Weights, src.Skin.Weights[idx])
	}
	return out
}
