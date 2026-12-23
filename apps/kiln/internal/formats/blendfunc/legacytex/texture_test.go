package legacytex

import "testing"

var textureTypes = map[string]Type{
	"clouds": Clouds, "wood": Wood, "marble": Marble, "magic": Magic, "blend": Blend, "stucci": Stucci,
	"musgrave": Musgrave, "voronoi": VoronoiTex, "distnoise": DistortedNoise,
}

// textureFromParams builds a texture from the RNA property values a generator set on a new data-block.
func textureFromParams(typ Type, p params) Texture {
	t := Default(typ)
	for k, v := range p {
		f, _ := v.(float64)
		switch k {
		case "noise_basis":
			t.NoiseBasis = Basis(f)
		case "noise_distortion":
			t.DistortBasis = Basis(f)
		case "noise_type":
			t.HardNoise = f == 1
		case "cloud_type", "wood_type", "marble_type", "progression", "stucci_type", "musgrave_type", "color_mode":
			t.SubType = int(f)
		case "noise_basis_2":
			t.Wave = Wave(f)
		case "noise_scale":
			t.NoiseSize = float32(f)
		case "noise_depth":
			t.NoiseDepth = int(f)
		case "turbulence":
			t.Turbulence = float32(f)
		case "dimension_max":
			t.H = float32(f)
		case "lacunarity":
			t.Lacunarity = float32(f)
		case "octaves":
			t.Octaves = float32(f)
		case "offset":
			t.Offset = float32(f)
		case "gain":
			t.Gain = float32(f)
		case "noise_intensity":
			t.OutScale = float32(f)
		case "distortion":
			t.Distortion = float32(f)
		case "distance_metric":
			t.Metric = Metric(f)
		case "minkovsky_exponent":
			t.Exponent = float32(f)
		case "weight_1", "weight_2", "weight_3", "weight_4":
			t.Weights[k[7]-'1'] = float32(f)
		case "intensity":
			t.Intensity = float32(f)
		case "contrast":
			t.Contrast = float32(f)
		case "saturation":
			t.Saturation = float32(f)
		case "factor_red":
			t.RGBFactor[0] = float32(f)
		case "factor_green":
			t.RGBFactor[1] = float32(f)
		case "factor_blue":
			t.RGBFactor[2] = float32(f)
		case "use_clamp":
			t.NoClamp = v == false
		case "use_interpolation":
			t.Interpolation = v == true
		case "filter_size":
			t.FilterSize = float32(f)
		case "extension":
			t.Extension = Extension(f)
		case "repeat_x":
			t.Repeat[0] = int(f)
		case "repeat_y":
			t.Repeat[1] = int(f)
		case "use_mirror_x":
			t.Mirror[0] = v == true
		case "use_mirror_y":
			t.Mirror[1] = v == true
		case "use_checker_odd":
			t.CheckerOdd = v == true
		case "use_checker_even":
			t.CheckerEven = v == true
		case "checker_distance":
			t.CheckerDistance = float32(f)
		case "crop_min_x":
			t.Crop[0] = float32(f)
		case "crop_min_y":
			t.Crop[1] = float32(f)
		case "crop_max_x":
			t.Crop[2] = float32(f)
		case "crop_max_y":
			t.Crop[3] = float32(f)
		case "use_flip_axis":
			t.FlipAxis = v == "VERTICAL" || v == true
		case "use_alpha":
			t.UseAlpha = v == true
		case "use_calculate_alpha":
			t.CalcAlpha = v == true
		case "invert_alpha":
			t.InvertAlpha = v == true
		default:
			panic("unknown texture param " + k)
		}
	}
	return t
}

func TestTexturesMatchBlender(t *testing.T) {
	for name, typ := range textureTypes {
		g := loadGolden(t, "textures_"+name)
		pts := g.in("p")
		for _, tc := range g.Cases {
			tex := textureFromParams(typ, tc.Params)
			c := newChecker(t, tc.Name)
			rgb := tc.Out["rgb"]
			for i := 0; i < g.N; i++ {
				r := tex.Evaluate(pts.vec3(i))
				c.near("tin", i, r.Intensity, tc.Out["tin"][i])
				if r.HasColor != (rgb != nil) {
					t.Fatalf("%s: HasColor %v", tc.Name, r.HasColor)
				}
				if rgb != nil {
					for a := 0; a < 3; a++ {
						c.near("rgb", 3*i+a, r.RGBA[a], rgb[3*i+a])
					}
				}
			}
			c.done()
		}
	}
}
