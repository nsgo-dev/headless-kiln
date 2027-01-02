package scenecore7

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// cardLight is how many times as bright as plain paper the middle of the card is before the model, and cardSpread how softly it ends, as a sine.
	cardLight, cardSpread = 3.3, 0.13
	// cardHeight is the sine of how far below the horizon the middle of the card is seen, and cardLean how much higher and lower that is where the card stands highest and lowest.
	cardHeight, cardLean = 0.28, 0.15
	// cardShade is what the card leaves of the paper's light around it, and cardFoot what the paper at the model's foot has more than that.
	cardShade, cardFoot = 0.4, 1.3
	// cardLeast is the least share of its light a part of the room keeps when the card goes up.
	cardLeast = 0.25
	// cardRounds is how often the card's wide light is taken out.
	cardRounds = 6
)

// card is how much more than plain paper, in shares of its light, the paper of a room turned by yaw gives back toward a direction with a card leaning over it. An upright plate seen from a little above mirrors the paper before it and nothing else, and paper of one brightness shows there as one flat grey, or as khaki in brass. So a card with a soft gradient leans over the paper, as photographers put one before flat metal: whatever part of it a plate mirrors runs from bright to dark. It is brighter before the model than behind it, which tells the front of a box from its sides, and it leans, so that the gradient runs across a plate and not along its edges.
func card(toward math3d.Vec3, yaw float32) float32 {
	paper := softStep(-toward.Y * 8)
	if paper == 0 {
		return 0
	}
	turn := math.Atan2(float64(toward.X), float64(toward.Z)) - float64(yaw)
	off := (float64(-toward.Y) - cardHeight - cardLean*math.Sin(turn)) / cardSpread
	light := cardLight * (1 + 0.35*math.Cos(turn)) * math.Exp(-off*off/2)
	return paper * (float32(light) + cardShade + cardFoot*softStep((-toward.Y-0.45)/0.3) - 1)
}

// bakeMirrored bakes what metal and gloss mirror of the room of key: room, which stays as it is, with the softboxes as bright as key has them and the card before them.
func bakeMirrored(room *render3d.HDRCubemap, key roomKey) (*render3d.HDRCubemap, error) {
	carded := *room
	carded.Mips = nil
	for f := range carded.Faces {
		carded.Faces[f] = slices.Clone(carded.Faces[f])
	}
	if key.panels > 0 {
		eachTexel(&carded, func(c *[3]float32, toward math3d.Vec3, _ float32) {
			k := 1 + (key.panels-1)*(1-softStep(-toward.Y*8))
			c[0], c[1], c[2] = c[0]*k, c[1]*k, c[2]*k
		})
	}
	hangCard(&carded, key, 1)
	// The size and samples NSGo Game bakes a scene's sky with.
	return render3d.PrefilterEnvironmentHDR(&carded, render3d.PrefilterOptions{BaseSize: 16, MipLevels: 4, SampleCount: 16})
}

// hangCard adds share, 0 to 1, of the card to room, which is the room of key. Only what mirrors shows it: a matte surface gathers the light of half the room, in which nothing finer than the nine lowest spherical harmonics counts, and the card comes without those.
func hangCard(room *render3d.HDRCubemap, key roomKey, share float32) {
	paper := [3]float32{key.paper.X, key.paper.Y, key.paper.Z}
	if key.paper == (math3d.Vec3{}) {
		paper = room.Sample(math3d.Vec3{Y: -1})
	}
	// more is what the card adds toward each texel, in shares of the paper's light, and least the most it may take there.
	more := make([]float32, 0, len(room.Faces)*room.Size*room.Size)
	least := make([]float32, 0, cap(more))
	eachTexel(room, func(c *[3]float32, toward math3d.Vec3, _ float32) {
		more = append(more, share*card(toward, key.yaw))
		most := float32(math.Inf(1))
		for k, p := range paper {
			if p > 0 {
				most = min(most, c[k]/p)
			}
		}
		least = append(least, (cardLeast-1)*most)
	})
	// What a dark corner cannot give is taken elsewhere in the next round.
	for range cardRounds {
		var wide [9]float32
		i := 0
		eachTexel(room, func(_ *[3]float32, toward math3d.Vec3, solid float32) {
			if m := more[i] * solid; m != 0 {
				for k, h := range harmonics(toward) {
					wide[k] += m * h
				}
			}
			i++
		})
		i = 0
		eachTexel(room, func(_ *[3]float32, toward math3d.Vec3, _ float32) {
			for k, h := range harmonics(toward) {
				more[i] -= wide[k] * h
			}
			more[i] = max(more[i], least[i])
			i++
		})
	}
	i := 0
	eachTexel(room, func(c *[3]float32, _ math3d.Vec3, _ float32) {
		for k, p := range paper {
			c[k] += p * more[i]
		}
		i++
	})
}

// harmonics are the values of the spherical harmonics up to the second degree toward d.
func harmonics(d math3d.Vec3) [9]float32 {
	return [9]float32{
		0.282095,
		0.488603 * d.Y, 0.488603 * d.Z, 0.488603 * d.X,
		1.092548 * d.X * d.Y, 1.092548 * d.Y * d.Z, 1.092548 * d.X * d.Z,
		0.315392 * (3*d.Y*d.Y - 1), 0.546274 * (d.X*d.X - d.Z*d.Z),
	}
}
