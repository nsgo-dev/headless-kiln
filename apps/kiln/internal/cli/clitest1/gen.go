package clitest1

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

const GenKey = "sk-gen-secret-abcdef123456"

func GenPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range 64 {
		img.Set(i%8, i/8, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// stepStates is a kiln character document's steps as name=state.
func StepStates(doc clicore.CharacterResult) string {
	var states []string
	for _, s := range doc.Steps {
		states = append(states, s.Name+"="+s.State)
	}
	return strings.Join(states, " ")
}
