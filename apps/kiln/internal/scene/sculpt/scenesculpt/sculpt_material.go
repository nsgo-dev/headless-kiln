package scenesculpt

import (
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// compileSculptMaterialLook validates the alpha, glass, sidedness, unlit, emissive, clearcoat, sheen and subsurface keys of material m and sets them on mat. field gives the path of one of m's keys.
func compileSculptMaterialLook(field func(key string) string, m *SculptMaterial, mat *scenemodel.Material) error {
	if m.Alpha != nil {
		a, err := SculptUnit(field("alpha"), m.Alpha, 1)
		if err != nil {
			return err
		}
		mat.BaseColor.W = a
		if a < 1 {
			mat.AlphaMode = render3d.AlphaBlend
		}
	}
	t, err := SculptUnit(field("transmission"), m.Transmission, 0)
	if err != nil {
		return err
	}
	for _, k := range []struct {
		key      string
		v        *float64
		from, to float64
		fix      string
	}{
		{"ior", m.IOR, 1, 4, "window glass is 1.5, water 1.33, sapphire 1.77, diamond 2.42"},
		{"colorDepth", m.ColorDepth, 1e-6, 1e6, "it is how far light goes through the glass before it has the color, in metres"},
	} {
		switch {
		case k.v == nil:
		case !(*k.v >= k.from && *k.v <= k.to):
			return SculptFieldErrFix(field(k.key), k.fix, "must be between %g and %g, got %v", k.from, k.to, *k.v)
		case t == 0:
			return SculptFieldErrFix(field(k.key), "add transmission: 1, or drop "+k.key, "%s says how light goes through the material, which lets none through", k.key)
		}
	}
	if t > 0 {
		if m.DoubleSided {
			return SculptFieldErrFix(field("doubleSided"), "drop doubleSided", "light goes through both sides of glass already")
		}
		ior, depth := 0.0, 0.0
		if m.IOR != nil {
			ior = *m.IOR
		}
		if m.ColorDepth != nil {
			depth = *m.ColorDepth
		}
		glassvolume.Fill(mat, float64(t), ior, depth)
		if m.Roughness == nil {
			mat.Roughness = glassvolume.Roughness
		}
	}
	mat.DoubleSided = m.DoubleSided
	mat.Unlit = m.Unlit
	strength := 1.0
	if m.EmissiveStrength != nil {
		if err := CheckFinite(field("emissiveStrength"), *m.EmissiveStrength); err != nil {
			return err
		}
		if *m.EmissiveStrength < 0 {
			return SculptFieldErr(field("emissiveStrength"), "must be non-negative, got %v", *m.EmissiveStrength)
		}
		if strings.TrimSpace(m.Emissive) == "" {
			return SculptFieldErrFix(field("emissiveStrength"), "add emissive, the colour the surface gives off", "emissiveStrength scales emissive, which the material does not set")
		}
		strength = *m.EmissiveStrength
	}
	if strings.TrimSpace(m.Emissive) != "" {
		c, err := ParseSculptColor(field("emissive"), m.Emissive)
		if err != nil {
			return err
		}
		mat.Emissive = math3d.Vec3{X: float32(float64(c.X) * strength), Y: float32(float64(c.Y) * strength), Z: float32(float64(c.Z) * strength)}
		if math.IsInf(float64(mat.Emissive.X+mat.Emissive.Y+mat.Emissive.Z), 0) {
			return SculptFieldErr(field("emissiveStrength"), "is too large, got %v", strength)
		}
	}
	if mat.Clearcoat, err = SculptUnit(field("clearcoat"), m.Clearcoat, 0); err != nil {
		return err
	}
	if mat.ClearcoatRoughness, err = SculptUnit(field("clearcoatRoughness"), m.ClearcoatRoughness, 0); err != nil {
		return err
	}
	if sh := m.Sheen; sh != nil {
		c := math3d.Vec4{X: 1, Y: 1, Z: 1}
		if strings.TrimSpace(sh.Color) != "" {
			if c, err = ParseSculptColor(loaderr.Join(field("sheen"), "color"), sh.Color); err != nil {
				return err
			}
		}
		strength, err := SculptUnit(loaderr.Join(field("sheen"), "strength"), sh.Strength, 1)
		if err != nil {
			return err
		}
		rough, err := SculptUnit(loaderr.Join(field("sheen"), "roughness"), sh.Roughness, resource.DefaultSheenRoughness)
		if err != nil {
			return err
		}
		mat.Sheen = render3d.SheenFeature{Color: [3]float32{c.X * strength, c.Y * strength, c.Z * strength}, Roughness: rough}
	}
	if ss := m.Subsurface; ss != nil {
		amount := ss.Amount
		if mat.Subsurface.Amount, err = SculptUnit(loaderr.Join(field("subsurface"), "amount"), &amount, 0); err != nil {
			return err
		}
		if err := CheckFinite(loaderr.Join(field("subsurface"), "radius"), ss.Radius); err != nil {
			return err
		}
		if ss.Radius < 0 {
			return SculptFieldErr(loaderr.Join(field("subsurface"), "radius"), "must be non-negative, got %v", ss.Radius)
		}
		mat.Subsurface.Radius = float32(ss.Radius)
		c := math3d.Vec4{X: 1, Y: 1, Z: 1}
		if strings.TrimSpace(ss.Color) != "" {
			if c, err = ParseSculptColor(loaderr.Join(field("subsurface"), "color"), ss.Color); err != nil {
				return err
			}
		}
		mat.Subsurface.Color = [3]float32{c.X, c.Y, c.Z}
	}
	return nil
}

// withAlpha is c with the alpha of the material whose base colour is m: painting and baking replace a part's base colour with white or a shared colour, and the material's opacity must survive that.
func WithAlpha(c, m math3d.Vec4) math3d.Vec4 {
	c.W = m.W
	return c
}
