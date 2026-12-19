package scenecore4

// ImportCameraNear is the near plane of an imported scene's camera at dist from the model's centre, nil for a camera over a metre away, where NSGo Game's default of 0.1 m stays well in front of the model; a camera framing a smaller part stands too close for that.
func ImportCameraNear(dist float64) *float32 {
	if dist > 1 {
		return nil
	}
	near := NearPlane(float32(dist))
	return &near
}
