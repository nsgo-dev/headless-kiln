package scene

import (
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// compileSculptMaterialLook validates the alpha, sidedness, unlit and emissive keys of material m and sets them on mat. field gives the path of one of m's keys.
func compileSculptMaterialLook(field func(key string) string, m *SculptMaterial, mat *scenemodel.Material) error {
	if m.Alpha != nil {
		a, err := sculptUnit(field("alpha"), m.Alpha, 1)
		if err != nil {
			return err
		}
		mat.BaseColor.W = a
		if a < 1 {
			mat.AlphaMode = render3d.AlphaBlend
		}
	}
	mat.DoubleSided = m.DoubleSided
	mat.Unlit = m.Unlit
	strength := 1.0
	if m.EmissiveStrength != nil {
		if err := checkFinite(field("emissiveStrength"), *m.EmissiveStrength); err != nil {
			return err
		}
		if *m.EmissiveStrength < 0 {
			return sculptFieldErr(field("emissiveStrength"), "must be non-negative, got %v", *m.EmissiveStrength)
		}
		if strings.TrimSpace(m.Emissive) == "" {
			return sculptFieldErrFix(field("emissiveStrength"), "add emissive, the colour the surface gives off", "emissiveStrength scales emissive, which the material does not set")
		}
		strength = *m.EmissiveStrength
	}
	if strings.TrimSpace(m.Emissive) != "" {
		c, err := parseSculptColor(field("emissive"), m.Emissive)
		if err != nil {
			return err
		}
		mat.Emissive = math3d.Vec3{X: float32(float64(c.X) * strength), Y: float32(float64(c.Y) * strength), Z: float32(float64(c.Z) * strength)}
		if math.IsInf(float64(mat.Emissive.X+mat.Emissive.Y+mat.Emissive.Z), 0) {
			return sculptFieldErr(field("emissiveStrength"), "is too large, got %v", strength)
		}
	}
	return nil
}

// withAlpha is c with the alpha of the material whose base colour is m: painting and baking replace a part's base colour with white or a shared colour, and the material's opacity must survive that.
func withAlpha(c, m math3d.Vec4) math3d.Vec4 {
	c.W = m.W
	return c
}
