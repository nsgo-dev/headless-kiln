package cmdc

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
)

// facingSocket is a socket at pos with its +Z along the unit vector forward and its +Y as near to up as that allows.
func facingSocket(name string, pos, forward [3]float64) authormeshislands.SocketSpec {
	yaw := 0.0
	if forward[0] != 0 || forward[2] != 0 {
		yaw = math.Atan2(forward[0], forward[2])
	}
	pitch := -math.Asin(max(-1, min(1, forward[1])))
	return authormeshislands.SocketSpec{
		Name:          name,
		LocalPosition: pos,
		LocalEulerDeg: [3]float64{pitch * 180 / math.Pi, yaw * 180 / math.Pi, 0},
		HasRotation:   pitch != 0 || yaw != 0,
	}
}
