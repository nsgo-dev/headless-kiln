package scenecore

// UDIMTileOffset converts a standard UDIM tile number (>= 1001) to its integer
// (u, v) tile origin in UV space (1001 -> (0,0), 1002 -> (1,0), 1011 -> (0,1)).
func UDIMTileOffset(tile int) (uOff, vOff int, ok bool) {
	if tile < 1001 {
		return 0, 0, false
	}
	idx := tile - 1001
	return idx % 10, idx / 10, true
}
