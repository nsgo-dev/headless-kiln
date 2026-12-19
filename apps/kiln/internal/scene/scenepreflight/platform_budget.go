package scenepreflight

import (
	"fmt"
	"strings"
)

// PlatformProfile names a per-asset platform budget. kiln glbbudget, kiln preflight and kiln budgetfit all read their limits from PlatformBudgetFor, so one asset is judged the same way by each.
type PlatformProfile string

const (
	PlatformMobile  PlatformProfile = "mobile"
	PlatformWeb     PlatformProfile = "web"
	PlatformVR      PlatformProfile = "vr"
	PlatformNSGo    PlatformProfile = "nsgo"
	PlatformDesktop PlatformProfile = "desktop"
	PlatformConsole PlatformProfile = "console"
	PlatformHero    PlatformProfile = "hero"
)

// PlatformProfiles lists every platform profile, from the tightest budget to the loosest.
func PlatformProfiles() []PlatformProfile {
	return []PlatformProfile{PlatformMobile, PlatformWeb, PlatformVR, PlatformNSGo, PlatformDesktop, PlatformConsole, PlatformHero}
}

// PlatformProfileNames is PlatformProfiles as the text of a flag's help or an error.
func PlatformProfileNames() string {
	ps := PlatformProfiles()
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = string(p)
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// ParsePlatformProfile parses a platform profile name, ignoring case and surrounding space.
func ParsePlatformProfile(s string) (PlatformProfile, error) {
	p := PlatformProfile(strings.ToLower(strings.TrimSpace(s)))
	for _, known := range PlatformProfiles() {
		if p == known {
			return p, nil
		}
	}
	return "", fmt.Errorf("unknown platform profile %q (want %s)", s, PlatformProfileNames())
}

// PlatformBudget is what one asset may cost on a platform. A zero limit is no limit.
type PlatformBudget struct {
	Profile       PlatformProfile `json:"profile"`
	MaxFileBytes  int64           `json:"maxFileBytes"`
	MaxVRAMBytes  int64           `json:"maxVramBytes"`
	MaxTriangles  int             `json:"maxTriangles"`
	MaxDrawCalls  int             `json:"maxDrawCalls"`
	MaxMaterials  int             `json:"maxMaterials"`
	MaxBones      int             `json:"maxBones"`
	MaxInfluences int             `json:"maxInfluences"`
	MaxTextureDim int             `json:"maxTextureDim"`
}

const platformMiB = 1024 * 1024

// PlatformBudgetFor returns the budget of profile p. Every profile allows 4 influences per vertex, the most NSGo Game skins with.
func PlatformBudgetFor(p PlatformProfile) (PlatformBudget, error) {
	p, err := ParsePlatformProfile(string(p))
	if err != nil {
		return PlatformBudget{}, err
	}
	b := PlatformBudget{Profile: p, MaxInfluences: 4}
	switch p {
	case PlatformMobile:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 5*platformMiB, 16*platformMiB, 15000, 8, 8, 64, 1024
	case PlatformWeb:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 10*platformMiB, 32*platformMiB, 30000, 16, 16, 75, 2048
	case PlatformVR:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 10*platformMiB, 32*platformMiB, 30000, 4, 4, 64, 2048
	case PlatformNSGo:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 10*platformMiB, 32*platformMiB, 50000, 8, 8, 64, 2048
	case PlatformDesktop:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 50*platformMiB, 128*platformMiB, 100000, 32, 32, 128, 4096
	case PlatformConsole:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 75*platformMiB, 192*platformMiB, 150000, 48, 48, 192, 4096
	case PlatformHero:
		b.MaxFileBytes, b.MaxVRAMBytes, b.MaxTriangles, b.MaxDrawCalls, b.MaxMaterials, b.MaxBones, b.MaxTextureDim = 100*platformMiB, 256*platformMiB, 250000, 64, 64, 256, 4096
	}
	return b, nil
}
