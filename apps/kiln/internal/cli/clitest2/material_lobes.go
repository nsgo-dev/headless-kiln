package clitest2

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func AssertSolidSubsurface(t *testing.T, m gltf.Material, amount, radius float32) {
	t.Helper()
	if m.DiffuseTransmission == nil || m.DiffuseTransmission.Factor != amount || m.Volume == nil || m.Volume.ThicknessFactor != radius || m.Volume.AttenuationDistance != radius {
		t.Errorf("%s: diffuse transmission %+v volume %+v, want amount %g and radius %g", m.Name, m.DiffuseTransmission, m.Volume, amount, radius)
	}
}
