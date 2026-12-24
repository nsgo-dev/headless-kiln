package colorcycle

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

func shaderCycles(t *testing.T) []Cycle {
	t.Helper()
	pal := testPalette(24)
	ranges := []Range{mustRange(t, "2:7:8:fwd"), mustRange(t, "8:13:2.5:rev"), mustRange(t, "16:23:6:pingpong")}
	return []Cycle{
		{Palette: pal, FPS: 12, Ranges: ranges},
		{Palette: pal, FPS: 12, Ranges: ranges, Blend: true},
	}
}

// compileCheck compiles src as NSGo Game compiles a custom material with the colour cycling params, on NSGo's software device.
func compileCheck(src string) error {
	var sentinel gpu.BindGroupLayout
	return render3d.CompileCheckDesc(render3d.CustomShaderDesc{
		Label:    "kiln-colorcycle",
		Language: render3d.ShaderWGSL,
		Source:   src,
		Params: []render3d.ShaderParamDesc{
			{Name: "cycle_index", Kind: render3d.ParamTexture},
			{Name: "cycle_palette", Kind: render3d.ParamTexture},
			{Name: "cycle_speed", Kind: render3d.ParamFloat},
			{Name: "cycle_offset", Kind: render3d.ParamFloat},
		},
		CameraLayout: &sentinel,
		DrawLayout:   &sentinel,
		Frame:        true,
	})
}

// TestWGSLCompiles compiles the generated material, stepped and blended, and checks that the checker rejects a broken call.
func TestWGSLCompiles(t *testing.T) {
	for _, c := range shaderCycles(t) {
		src, err := WGSL(c.Params(1000, "water-index.png", "water-palette.png"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(src)
		if err := compileCheck(s); err != nil {
			t.Errorf("blend=%v: %v\n%s", c.Blend, err, s)
		}
		for _, r := range c.Ranges {
			want := fmt.Sprintf("kiln_cycle_range(i, %d, %d, %s, %d, t)", r.Start, r.Len(), wgslFloat(r.Rate.Float()), int(r.Dir))
			if !strings.Contains(s, want) {
				t.Errorf("blend=%v: no %q", c.Blend, want)
			}
		}
		if got := strings.Contains(s, "mix(c0, c1"); got != c.Blend {
			t.Errorf("blend=%v: mixes %v", c.Blend, got)
		}
		broken := strings.Replace(s, "kiln_cycle_range(i, 2, 6, 8.0, 0, t)", "kiln_cycle_range(i, 2, 6, 8.0, 0)", 1)
		if err := compileCheck(broken); err == nil {
			t.Error("CompileCheckDesc accepted a call with a missing argument")
		}
	}
}

// TestGodotShaderStructure checks the Godot shader structurally, as no Godot compiler is at hand: its header, uniforms, one branch per range and balanced brackets.
func TestGodotShaderStructure(t *testing.T) {
	for _, c := range shaderCycles(t) {
		src, err := Godot(c.Params(1000, "water-index.png", "water-palette.png"))
		if err != nil {
			t.Fatal(err)
		}
		s := string(src)
		for _, want := range []string{"shader_type canvas_item;", "uniform sampler2D cycle_palette", "void fragment()", "COLOR = kiln_cycle(", "water-index.png", "water-palette.png"} {
			if !strings.Contains(s, want) {
				t.Errorf("blend=%v: no %q", c.Blend, want)
			}
		}
		if n := strings.Count(s, "return kiln_cycle_range("); n != len(c.Ranges) {
			t.Errorf("blend=%v: %d range branches, want %d", c.Blend, n, len(c.Ranges))
		}
		if got := strings.Contains(s, "mix(c0, c1"); got != c.Blend {
			t.Errorf("blend=%v: mixes %v", c.Blend, got)
		}
		if strings.Contains(s, "{{") || strings.Contains(s, "<no value>") {
			t.Errorf("blend=%v: unexpanded template", c.Blend)
		}
		if err := balanced(s); err != nil {
			t.Errorf("blend=%v: %v", c.Blend, err)
		}
	}
}

func balanced(src string) error {
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	var stack []rune
	for ln, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		for _, r := range line {
			switch r {
			case '(', '[', '{':
				stack = append(stack, r)
			case ')', ']', '}':
				if len(stack) == 0 || stack[len(stack)-1] != pairs[r] {
					return fmt.Errorf("line %d: unmatched %q", ln+1, r)
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) != 0 {
		return fmt.Errorf("%d unclosed brackets", len(stack))
	}
	return nil
}

func TestTextures(t *testing.T) {
	img := testImage()
	idx := IndexTexture(img)
	for i, p := range img.Pix {
		if c := idx.NRGBAAt(i%6, i/6); c.R != p || c.G != p || c.B != p || c.A != 255 {
			t.Fatalf("texel %d is %v, want index %d", i, c, p)
		}
	}
	pal := testPalette(5)
	tex := PaletteTexture(pal)
	if tex.Rect.Dx() != 5 || tex.Rect.Dy() != 1 {
		t.Fatalf("palette texture %v", tex.Rect)
	}
	for i, c := range pal {
		if tex.NRGBAAt(i, 0) != c {
			t.Errorf("palette texel %d", i)
		}
	}
}
