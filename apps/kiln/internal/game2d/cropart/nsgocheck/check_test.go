// Package nsgocheck compiles a Go file kiln cropset generated, kept as crops_test.go and refreshed by cropart's TestGoFileMatchesNSGoCheck -update, against NSGo Game's real farming package.
package nsgocheck

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/farming"
)

// TestCropsGrowInNSGoGame holds the generated kinds to farming's own rules: each validates, has one frame a stage, and ripens on farming.Crop.WateredDay after its stages and days, its frame walking from seed to ripe.
func TestCropsGrowInNSGoGame(t *testing.T) {
	if len(Kinds) != 2 || Kinds[0].ID != Wheat.ID || Kinds[1].ID != Pumpkin.ID {
		t.Fatalf("kinds %+v", Kinds)
	}
	for _, k := range Kinds {
		if err := k.Validate(); err != nil {
			t.Fatalf("%s: %v", k.ID, err)
		}
		if len(Frames[k.ID]) != k.Stages || Withered[k.ID] != k.ID+"_withered" {
			t.Fatalf("%s: %d frames for %d stages, withered %q", k.ID, len(Frames[k.ID]), k.Stages, Withered[k.ID])
		}
		c := farming.Crop{Kind: k.ID}
		if Frame(c) != k.ID+"_seed" {
			t.Errorf("%s at stage 0 is %q", k.ID, Frame(c))
		}
		days := 0
		for {
			ripe, err := c.WateredDay(k)
			if err != nil {
				t.Fatal(err)
			}
			days++
			if ripe {
				break
			}
		}
		if days != (k.Stages-1)*k.DaysPerStage || Frame(c) != k.ID+"_ripe" {
			t.Errorf("%s ripened after %d days at %q", k.ID, days, Frame(c))
		}
	}
	if Frame(farming.Crop{Kind: "wheat", Stage: 9}) != "" || SoilWatered != "soil_watered" {
		t.Error("out-of-range stage or soil frame")
	}
}
