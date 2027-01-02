package rendercore

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
)

func TestWhyOnCPU(t *testing.T) {
	for _, c := range []struct {
		why  lightbake.CameraFallback
		want string
	}{
		{lightbake.CameraFallback{Reason: "light linking of more than 31 layers", Feature: "light linking of more than 31 layers"}, "the GPU path tracer cannot trace lights with a lightMask or shadowMask among more than 31 different layers; to stay on the GPU, put the objects on fewer layers"},
		{lightbake.CameraFallback{Reason: "fur", Feature: "fur", Object: "fox", Node: "coat"}, "the GPU path tracer cannot trace the fur strands of coat; to stay on the GPU, leave its fur out"},
		{lightbake.CameraFallback{Reason: "material 3: dispersion", Feature: "dispersion", Object: "prism"}, "the GPU path tracer cannot trace the dispersion of prism; to stay on the GPU, set its dispersion to 0"},
		{lightbake.CameraFallback{Reason: "transmissive shadows", Feature: "transmissive shadows"}, "the GPU path tracer cannot trace -transmissive-shadows through a part of it; to stay on the GPU, leave -transmissive-shadows out"},
		{lightbake.CameraFallback{Reason: "the GPU failed: lost", Feature: "the GPU failed: lost"}, "the GPU path tracer left this scene to the CPU: the GPU failed: lost"},
	} {
		if got := WhyOnCPU(c.why); got != c.want {
			t.Errorf("%+v: %q, want %q", c.why, got, c.want)
		}
		info := PathTracerFallback(DeviceAuto, c.why)
		if !info.LeftGPU || info.Device != DeviceCPU || !strings.HasSuffix(info.Fallback, c.want) {
			t.Errorf("%+v: %+v", c.why, info)
		}
	}
}

// TestHostClock checks that a slow picture is announced with its length once that is known, and followed, and that a quick one goes without a word.
func TestHostClock(t *testing.T) {
	var said []string
	at := time.Unix(1000, 0)
	c := &HostClock{Say: func(l string) { said = append(said, l) }, now: func() time.Time { return at }}
	hear := func(after time.Duration, done float64) {
		at = at.Add(after)
		c.Hear(lightbake.CameraHostProgress{Done: done})
	}
	hear(0, 0)
	for i := range 10 {
		hear(time.Second, float64(i+1)/10)
	}
	if len(said) != 0 {
		t.Errorf("a picture of 10 s says %q", said)
	}
	hear(0, 0)
	hear(time.Second, 0.005)
	hear(3*time.Second, 0.01)
	hear(time.Second, 0.02)
	hear(10*time.Second, 0.06)
	hear(10*time.Second, 0.1)
	hear(200*time.Second, 0.9)
	hear(25*time.Second, 1)
	if want := []string{"the CPU path-traces this picture in about 4 min", "path-traced 10% of the picture on the CPU, about 4 min left", "path-traced 90% of the picture on the CPU, about 25 s left"}; !slices.Equal(said, want) {
		t.Errorf("a picture of 250 s says %q, want %q", said, want)
	}
}
