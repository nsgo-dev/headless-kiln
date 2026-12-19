package authorglb

import (
	"slices"
	"testing"
)

// TestVRChatRankBoundaries holds each rank to its published limit: a value at a limit stays in the rank, one past it drops to the next, and past Poor is Very Poor.
func TestVRChatRankBoundaries(t *testing.T) {
	limits := map[string]struct{ pc, mobile [4]float64 }{}
	for _, l := range vrchatLimits {
		limits[l.Stat] = struct{ pc, mobile [4]float64 }{l.PC, l.Mobile}
	}
	cases := []struct {
		stat   string
		mobile bool
		value  float64
		want   string
	}{
		{"triangles", false, 32000, VRChatExcellent},
		{"triangles", false, 32001, VRChatGood},
		{"triangles", false, 70000, VRChatGood},
		{"triangles", false, 70001, VRChatVeryPoor},
		{"triangles", true, 7500, VRChatExcellent},
		{"triangles", true, 7501, VRChatGood},
		{"triangles", true, 15001, VRChatPoor},
		{"triangles", true, 20001, VRChatVeryPoor},
		{"textureMemoryMB", false, 40, VRChatExcellent},
		{"textureMemoryMB", false, 150.01, VRChatVeryPoor},
		{"textureMemoryMB", true, 18.5, VRChatMedium},
		{"skinnedMeshes", false, 2, VRChatGood},
		{"skinnedMeshes", true, 2, VRChatMedium},
		{"skinnedMeshes", true, 3, VRChatVeryPoor},
		{"materialSlots", true, 4, VRChatPoor},
		{"materialSlots", false, 5, VRChatGood},
		{"bones", false, 75, VRChatExcellent},
		{"bones", false, 400, VRChatPoor},
		{"bones", true, 91, VRChatMedium},
		{"bones", true, 151, VRChatVeryPoor},
	}
	for _, c := range cases {
		l := limits[c.stat].pc
		if c.mobile {
			l = limits[c.stat].mobile
		}
		if got := vrchatRankNames[vrchatRank(l, c.value)]; got != c.want {
			t.Errorf("%s %g (mobile %v): %s, want %s", c.stat, c.value, c.mobile, got, c.want)
		}
	}
	for _, c := range []struct {
		size [3]float64
		want string
	}{
		{[3]float64{2.5, 2.5, 2.5}, VRChatExcellent},
		{[3]float64{2.5, 2.51, 2.5}, VRChatGood},
		{[3]float64{4, 4, 4}, VRChatGood},
		{[3]float64{5, 6, 5}, VRChatMedium},
		{[3]float64{5, 6.01, 5}, VRChatVeryPoor},
	} {
		if got := vrchatRankNames[vrchatBoundsRank(c.size)]; got != c.want {
			t.Errorf("bounds %v: %s, want %s", c.size, got, c.want)
		}
	}
}

// TestNormalizeUGCOptions fills in the defaults and turns away options another platform or kind owns.
func TestNormalizeUGCOptions(t *testing.T) {
	o := UGCOptions{Platform: "VRChat"}
	if err := NormalizeUGCOptions(&o); err != nil || o.Kind != UGCAvatar || o.Fit != VRChatPC || o.Rank != "good" {
		t.Fatalf("vrchat defaults: %+v, %v", o, err)
	}
	for _, bad := range []UGCOptions{
		{Platform: "secondlife"},
		{Platform: UGCVRChat, Kind: UGCAccessory},
		{Platform: UGCVRChat, Rank: "verypoor"},
		{Platform: UGCVRChat, Fit: "quest"},
		{Platform: UGCRoblox, Kind: UGCAccessory},
		{Platform: UGCRoblox, Kind: UGCAccessory, Attachment: "HatAtt"},
		{Platform: UGCRoblox, Attachment: "HatAttachment"},
		{Platform: UGCRoblox, Rank: "good"},
	} {
		if err := NormalizeUGCOptions(&bad); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	o = UGCOptions{Platform: UGCRoblox, Kind: UGCClothing, Attachment: "BodyFrontAttachment"}
	if err := NormalizeUGCOptions(&o); err != nil {
		t.Fatal(err)
	}
	if got := RobloxAccessoryAttachments(); len(got) != 14 || !slices.Contains(got, "HatAttachment") || !slices.Contains(got, "WaistBackAttachment") {
		t.Errorf("accessory attachments %v", got)
	}
}
