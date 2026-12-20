package clitests10

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// writeGlowPanelsGLB writes two double-sided quads facing +Z side by side: Plate (x -1 to -0.1, metallic 1, roughness 0.25) and Glow (x 0.1 to 1, metallic 0, roughness 0.75, emissiveFactor glow).
func writeGlowPanelsGLB(t *testing.T, path string, glow [3]float32) {
	t.Helper()
	var bin []byte
	var views, accessors, prims []any
	view := func(data []byte) int {
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)})
		bin = append(bin, data...)
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		return len(views) - 1
	}
	for i, x := range [][2]float32{{-1, -0.1}, {0.1, 1}} {
		var pos, nrm, idx []byte
		for _, v := range [][3]float32{{x[0], 0, 0}, {x[1], 0, 0}, {x[1], 1, 0}, {x[0], 1, 0}} {
			for _, c := range v {
				pos = binary.LittleEndian.AppendUint32(pos, math.Float32bits(c))
			}
			for _, c := range []float32{0, 0, 1} {
				nrm = binary.LittleEndian.AppendUint32(nrm, math.Float32bits(c))
			}
		}
		for _, k := range []uint16{0, 1, 2, 0, 2, 3} {
			idx = binary.LittleEndian.AppendUint16(idx, k)
		}
		accessors = append(accessors,
			map[string]any{"bufferView": view(pos), "componentType": 5126, "count": 4, "type": "VEC3", "min": []float32{x[0], 0, 0}, "max": []float32{x[1], 1, 0}},
			map[string]any{"bufferView": view(nrm), "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": view(idx), "componentType": 5123, "count": 6, "type": "SCALAR"},
		)
		prims = append(prims, map[string]any{"attributes": map[string]int{"POSITION": 3 * i, "NORMAL": 3*i + 1}, "indices": 3*i + 2, "material": i})
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "Panels", "mesh": 0}},
		"meshes": []any{map[string]any{"name": "Panels", "primitives": prims}},
		"materials": []any{
			map[string]any{"name": "Plate", "doubleSided": true, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.6, 0.6, 0.6, 1}, "metallicFactor": 1, "roughnessFactor": 0.25}},
			map[string]any{"name": "Glow", "doubleSided": true, "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float32{0.2, 0.2, 0.2, 1}, "metallicFactor": 0, "roughnessFactor": 0.75}, "emissiveFactor": glow},
		},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(js)+8+len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(js)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, js...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSpriteEmissionAndMaskMaps(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "panels.glb")
	glow := [3]float32{1, 0.5, 0}
	writeGlowPanelsGLB(t, glb, glow)
	args := []string{"-subjects", glb, "-size", "48x24", "-dirs", "2", "-elevation", "0", "-trim", "-emission-map", "-mask-map"}
	doc, _, atlasData := clitest4.BakeAtlas(t, dir, "glow", args...)

	if doc.EmissionAtlas != spritesheet.EmissionAtlasPath(doc.File) || doc.MaskAtlas != spritesheet.MaskAtlasPath(doc.File) {
		t.Fatalf("companion paths emission=%q mask=%q for %q", doc.EmissionAtlas, doc.MaskAtlas, doc.File)
	}
	if doc.MaskChannels == nil || *doc.MaskChannels != spritesheet.MaskChannels {
		t.Fatalf("doc maskChannels = %+v, want %+v", doc.MaskChannels, spritesheet.MaskChannels)
	}
	var tp struct {
		Frames map[string]struct {
			Frame struct{ X, Y, W, H int } `json:"frame"`
		} `json:"frames"`
		Meta struct {
			EmissionAtlas string               `json:"emissionAtlas"`
			MaskAtlas     string               `json:"maskAtlas"`
			MaskChannels  spritesheet.Channels `json:"maskChannels"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(atlasData, &tp); err != nil {
		t.Fatal(err)
	}
	if tp.Meta.EmissionAtlas != "glow_emission.png" || tp.Meta.MaskAtlas != "glow_mask.png" || tp.Meta.MaskChannels != (spritesheet.Channels{R: "metallic", G: "roughness", B: "material-id", A: "alpha"}) {
		t.Fatalf("texturepacker meta %+v", tp.Meta)
	}
	if len(tp.Frames) != 2 {
		t.Fatalf("got %d frames, want 2", len(tp.Frames))
	}

	beauty := decodeRGBAFile(t, doc.File)
	emission := decodeRGBAFile(t, doc.EmissionAtlas)
	mask := decodeRGBAFile(t, doc.MaskAtlas)
	assertAlphaAligned(t, "emission", beauty, emission)
	assertAlphaAligned(t, "mask", beauty, mask)

	er, eg, eb := renderpasses.EmissionSRGB(math3d.Vec3{X: glow[0], Y: glow[1], Z: glow[2]})
	glowRough, plateRough := renderpasses.UnitByte(0.75), renderpasses.UnitByte(0.25)
	glowID := uint8(0)
	for name, f := range tp.Frames {
		r := image.Rect(f.Frame.X, f.Frame.Y, f.Frame.X+f.Frame.W, f.Frame.Y+f.Frame.H)
		glowX, plateX := [2]int{math.MaxInt, -1}, [2]int{math.MaxInt, -1}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if beauty.RGBAAt(x, y).A != 255 {
					continue
				}
				e, m := emission.RGBAAt(x, y), mask.RGBAAt(x, y)
				glows := e.R != 0 || e.G != 0 || e.B != 0
				if m.B != 1 && m.B != 2 {
					t.Fatalf("%s (%d,%d): mask material id %d, want 1 or 2", name, x, y, m.B)
				}
				if glows {
					if glowID == 0 {
						glowID = m.B
					}
					if m.B != glowID || e.R != er || e.G != eg || e.B != eb || m.R != 0 || m.G != glowRough {
						t.Fatalf("%s (%d,%d): glowing pixel emission %v mask %v, want emission (%d,%d,%d) mask (0,%d,%d)", name, x, y, e, m, er, eg, eb, glowRough, glowID)
					}
					glowX = [2]int{min(glowX[0], x), max(glowX[1], x)}
					continue
				}
				if glowID != 0 && m.B == glowID {
					t.Fatalf("%s (%d,%d): the emissive material's pixel is black in the emission sheet", name, x, y)
				}
				if m.R != 255 || m.G != plateRough {
					t.Fatalf("%s (%d,%d): plate mask %v, want (255,%d,_)", name, x, y, m, plateRough)
				}
				plateX = [2]int{min(plateX[0], x), max(plateX[1], x)}
			}
		}
		if glowX[1] < 0 || plateX[1] < 0 {
			t.Fatalf("%s: want both glowing and plate pixels, got glow x %v plate x %v", name, glowX, plateX)
		}
		if glowX[0] <= plateX[1] && plateX[0] <= glowX[1] {
			t.Fatalf("%s: glowing pixels (x %v) overlap the plate's (x %v)", name, glowX, plateX)
		}
	}

	// -device cpu is deterministic, and the kiln atlas format records the same companions.
	doc2, _, kilnData := clitest4.BakeAtlas(t, filepath.Join(dir, "again"), "glow", append(args, "-atlas-format", "kiln")...)
	for _, p := range [][2]string{{doc.EmissionAtlas, doc2.EmissionAtlas}, {doc.MaskAtlas, doc2.MaskAtlas}} {
		a, _ := os.ReadFile(p[0])
		b, _ := os.ReadFile(p[1])
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatalf("%s and %s differ between runs", p[0], p[1])
		}
	}
	var ka spritesheet.Atlas
	if err := json.Unmarshal(kilnData, &ka); err != nil {
		t.Fatal(err)
	}
	if ka.EmissionAtlas != "glow_emission.png" || ka.MaskAtlas != "glow_mask.png" || ka.MaskChannels == nil || *ka.MaskChannels != spritesheet.MaskChannels {
		t.Fatalf("kiln atlas emissionAtlas=%q maskAtlas=%q maskChannels=%+v", ka.EmissionAtlas, ka.MaskAtlas, ka.MaskChannels)
	}

	code, _, stderr := clitest1.RunCapture(t, "sprite", "-cutout", "side", "-emission-map", "-mask-map", "-o", filepath.Join(dir, "cut.png"), glb)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-emission-map") || !strings.Contains(stderr, "-mask-map") || !strings.Contains(stderr, "-cutout") {
		t.Fatalf("-cutout with -emission-map -mask-map: exit %d, stderr %s", code, stderr)
	}
}
