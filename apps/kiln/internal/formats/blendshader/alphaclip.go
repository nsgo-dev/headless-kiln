package blendshader

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"

// Blender 4.2 dropped the Alpha Clip blend mode: a material is clipped by Math nodes before its Principled BSDF's Alpha, which Blender's glTF exporter finds (detect_alpha_clip in blender/exp/material/search_node_tree.py) and writes as alpha MASK with their cutoff. This is a port of that search over the flattened graph.

// alphaClip is the threshold a Principled BSDF's alpha passes before its Alpha input. The input is rewired to the alpha before the threshold, which is baked as it is, as glTF's mask cuts it; the BSDF is weighted as where the mask keeps it. The legacy alpha > cutoff is written as glTF's alpha >= cutoff, as the exporter writes it.
type alphaClip struct {
	bsdf   *node
	cutoff float32
	// strict is set for the legacy alpha > cutoff.
	strict bool
	// folded is set when the alpha before the threshold is constant: Blender's exporter reads the material's inlined nodes (bpy.types.InlineShaderNodes), where the threshold folds to the constant it gives, so the material keeps that alpha and is not clipped.
	folded bool
}

// keeps reports whether alpha a passes the threshold.
func (c *alphaClip) keeps(a float32) bool {
	if c.strict {
		return a > c.cutoff
	}
	return a >= c.cutoff
}

// detectAlphaClip finds a threshold before the Alpha input of the Principled BSDF bsdf, as Blender's exporter does, and rewires the input past it: Round (a cutoff of 0.5, false), 1 - (alpha < cutoff), 1 - (cutoff > alpha), and the legacy alpha > cutoff or cutoff < alpha. It returns nil when the alpha is not clipped.
func detectAlphaClip(bsdf *node) *alphaClip {
	in := bsdf.socket(principledNames["Alpha"]...)
	n := mathFeeding(in)
	if n == nil {
		return nil
	}
	clip := func(alpha *input, cutoff float32, strict bool) *alphaClip {
		in.src, in.def = alpha.src, convert(alpha.def, alpha.typ, in.typ)
		return &alphaClip{bsdf: bsdf, cutoff: cutoff, strict: strict}
	}
	switch op := blendfunc.MathOp(n.v.Int("custom1")); op {
	case blendfunc.MathRound:
		return clip(n.in[0], 0.5, false)
	case blendfunc.MathSubtract:
		if k, ok := constantInput(n.in[0]); !ok || k != 1 {
			break
		}
		m := mathFeeding(n.in[1])
		if m == nil {
			break
		}
		k0, ok0 := constantInput(m.in[0])
		k1, ok1 := constantInput(m.in[1])
		switch op2 := blendfunc.MathOp(m.v.Int("custom1")); {
		case op2 == blendfunc.MathLessThan && !ok0 && ok1:
			return clip(m.in[0], k1, false)
		case op2 == blendfunc.MathGreaterThan && ok0 && !ok1:
			return clip(m.in[1], k0, false)
		}
	case blendfunc.MathGreaterThan:
		if k1, ok := constantInput(n.in[1]); ok {
			return clip(n.in[0], k1, true)
		}
	case blendfunc.MathLessThan:
		if k0, ok := constantInput(n.in[0]); ok {
			return clip(n.in[1], k0, true)
		}
	}
	return nil
}

// mathFeeding returns the Math node whose output feeds in, nil for none.
func mathFeeding(in *input) *node {
	if in == nil || in.src == nil || in.src.node.idname != "ShaderNodeMath" || len(in.src.node.in) < 2 {
		return nil
	}
	return in.src.node
}

// constantInput returns the value of a float input that is constant as the exporter's get_constant takes it: its own value when nothing feeds it, or a Value node's, or an unlinked group input's.
func constantInput(in *input) (float32, bool) {
	if in.src == nil {
		return in.def.X, true
	}
	switch in.src.node.idname {
	case "ShaderNodeValue", "constant":
		return in.src.def.X, true
	}
	return 0, false
}
