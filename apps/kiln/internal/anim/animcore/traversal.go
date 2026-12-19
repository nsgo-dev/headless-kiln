package animcore

// handIndex is the detail layer's index of a's hand: 0 left, 1 right.
func HandIndex(a GaitArm) int {
	if a.Side < 0 {
		return 1
	}
	return 0
}
