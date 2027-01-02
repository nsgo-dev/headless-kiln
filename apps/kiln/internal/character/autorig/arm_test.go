package autorig

import "testing"

// TestWristPastANarrowSleeve finds the wrist of an arm measured on the hero recipe, whose forearm in its sleeve, 70% of the way along, is narrower than the wrist, where the ball of the thumb already starts: it is past the cuff, which sticks out at 74%.
func TestWristPastANarrowSleeve(t *testing.T) {
	arc := []float64{0, 0.042, 0.062, 0.083, 0.107, 0.131, 0.154, 0.178, 0.202, 0.226, 0.249, 0.273, 0.297, 0.321, 0.344, 0.366, 0.387, 0.409, 0.43, 0.452, 0.475, 0.499, 0.521, 0.542, 0.564, 0.585, 0.607, 0.63, 0.654, 0.678, 0.699, 0.721, 0.742, 0.764, 0.785, 0.809, 0.833, 0.857, 0.88, 0.904, 0.925, 0.947, 0.966, 0.976, 1}
	width := []float64{19.76, 19.3, 18.91, 18.64, 18.3, 7.06, 7.06, 6.9, 6.9, 6.9, 6.9, 6.9, 6.87, 6.9, 7.05, 6.95, 7, 7, 7.01, 6.66, 6.54, 6.32, 5.56, 5.58, 5.43, 5.31, 5.4, 5.19, 5.16, 5.04, 5.05, 5.41, 5.84, 5.66, 5.54, 6.86, 7.81, 8.34, 8.77, 5.02, 4.97, 6.11, 6.46, 6.08, 5.17}
	depth := []float64{5.76, 5.61, 5.49, 5.4, 5.31, 5.33, 5.42, 5.53, 5.6, 5.71, 5.81, 5.88, 5.93, 5.98, 6, 6, 5.97, 5.84, 5.66, 5.44, 5.16, 4.89, 4.66, 4.46, 4.28, 4.17, 4.07, 4.02, 4, 4.02, 4.02, 3.86, 3.62, 3.39, 3.01, 2.66, 2.47, 2.35, 2.14, 1.97, 1.81, 1.64, 1.39, 1.31, 1.28}
	if at, ok := wristIn(arc, width, depth, len(arc)); !ok || at < 0.745 || at > 0.785 {
		t.Errorf("the wrist is at %.3f (%v), want about 0.765", at, ok)
	}
}
