// Package scenebody turns a sculpt's body, written as one primitive with shape: body, into the parts of a person: trunk, neck, limbs, hands and feet of measured proportions in one skin, plain clothes over it, the skeleton it moves by and the frame its head stands in.
package scenebody

import "math"

type vec = [3]float64

// A figure is the measures of a person standing with the feet together and the arms held off the body, in metres: x to its left, y up, z to the front.
//
// The rows of the trunk are a height, half the breadth there, and where its front and its back are; those of a limb a place along the bone, 0 to 1, and how far its surface is outward, inward, to the front and to the back of it.
type figure struct {
	tall, head, chin  float64
	trunk             [][4]float64
	shoulder          vec
	hip, knee, ankle  vec
	upper, fore, hand float64
	thigh, shin       [][5]float64
	arm, forearm      [][5]float64
	delt              vec
	deltOut           float64
	neck              [2]float64
	trap              float64
	bust, pec, glute  vec
	foot, footWide    float64
	// palm is how broad the hand is for its length.
	palm  float64
	down  float64
	scoop [3]float64
	// crotch is how low the trunk reaches between the thighs.
	crotch                float64
	woman                 bool
	hem, sleeve, ease, in float64
	leg                   [2]float64
}

// The two measured adults are slim ones of ANSUR II, the survey of the US Army of 2012, which is in the public domain: 309 women and 393 men with a body mass index of 17 to 22.5. Joints and lengths are their means, and girths less up to one standard deviation, as a drawn figure is simpler; the woman's waist is slimmer still.
var figures = map[string]figure{
	"woman": {
		tall: 1.70, head: .252, chin: 1.448, woman: true,
		trunk:    [][4]float64{{.860, .1400, .0835, -.0975}, {.885, .1630, .0905, -.1065}, {.92, .1655, .096, -.109}, {.97, .1495, .0972, -.0952}, {1.03, .1250, .0914, -.0752}, {1.085, .1095, .085, -.066}, {1.14, .1125, .0849, -.0689}, {1.2, .123, .0902, -.0842}, {1.25, .1288, .0892, -.0942}, {1.3, .1238, .0761, -.0951}, {1.34, .1, .055, -.09}, {1.372, .072, .0325, -.0835}, {1.4, .0473, .0153, -.0693}},
		shoulder: vec{.151, 1.322, -.02}, hip: vec{.081, .885, -.004}, knee: vec{.074, .478, .007}, ankle: vec{.072, .073, -.022},
		upper: .286, fore: .244, hand: .182,
		thigh:   [][5]float64{{0, .0825, .0800, .087, .0915}, {.12, .0865, .0790, .0905, .0950}, {.3, .0845, .0740, .0915, .0885}, {.5, .0755, .0655, .0825, .0775}, {.72, .0640, .0590, .0680, .0640}, {.88, .0575, .0570, .0570, .0575}, {1, .0524, .0535, .0513, .0524}},
		shin:    [][5]float64{{0, .0557, .0569, .0545, .0545}, {.1, .0525, .0525, .0479, .0605}, {.27, .0533, .0501, .0394, .0725}, {.42, .0504, .0461, .0375, .0686}, {.6, .0411, .0368, .0346, .0508}, {.8, .0316, .0294, .0305, .036}, {.93, .029, .029, .0328, .0328}, {1, .0307, .0307, .0372, .035}},
		arm:     [][5]float64{{0, .0375, .0397, .0419, .0441}, {.25, .0408, .0375, .0441, .0463}, {.5, .0383, .0350, .0451, .0451}, {.75, .0357, .0345, .0405, .0405}, {1, .0382, .0376, .0352, .0364}},
		forearm: [][5]float64{{0, .0371, .0371, .0359, .0359}, {.18, .0432, .0396, .0362, .0362}, {.38, .0404, .0380, .0344, .0344}, {.65, .0319, .0307, .0264, .0264}, {.88, .0271, .0265, .0196, .0196}, {1, .0287, .0274, .0191, .0191}},
		delt:    vec{.035, .062, .041}, deltOut: .011, neck: [2]float64{.0475, .052}, trap: .030,
		bust: vec{.057, .055, .054}, glute: vec{.078, .080, .066}, foot: .246, palm: 1.06, footWide: 1, down: .96,
		crotch: .830, scoop: [3]float64{.098, -.014, .058}, hem: .925, sleeve: .27, ease: .0055, in: .010, leg: [2]float64{.058, .044},
	},
	"man": {
		tall: 1.84, head: .25, chin: 1.59,
		trunk:    [][4]float64{{.931, .1330, .0865, -.0995}, {.955, .1490, .0923, -.1063}, {.99, .1510, .0963, -.1083}, {1.05, .1480, .0998, -.0968}, {1.11, .1368, .0995, -.0845}, {1.17, .132, .0995, -.0805}, {1.24, .1412, .1037, -.0857}, {1.31, .1460, .1040, -.0970}, {1.38, .1500, .1010, -.1020}, {1.44, .1530, .0890, -.1070}, {1.485, .1382, .0676, -.1056}, {1.52, .088, .038, -.09}, {1.55, .0601, .021, -.075}},
		shoulder: vec{.168, 1.458, -.02}, hip: vec{.088, .95, -.004}, knee: vec{.084, .515, .007}, ankle: vec{.082, .080, -.024},
		upper: .32, fore: .275, hand: .202,
		thigh:   [][5]float64{{0, .0740, .0777, .0890, .0930}, {.12, .0775, .0804, .0935, .0955}, {.3, .0810, .0775, .0935, .0882}, {.5, .0767, .0678, .0842, .0777}, {.72, .0653, .061, .0697, .0653}, {.88, .0581, .0581, .0581, .0581}, {1, .0548, .0559, .0538, .0538}},
		shin:    [][5]float64{{0, .058, .0592, .0569, .0569}, {.1, .0545, .0545, .049, .0623}, {.25, .0562, .0531, .0406, .076}, {.4, .0526, .0484, .0389, .0715}, {.6, .0416, .0373, .0363, .0512}, {.8, .0335, .0314, .0325, .0389}, {.93, .0316, .0316, .0349, .0359}, {1, .0338, .0338, .0403, .0381}},
		arm:     [][5]float64{{0, .042, .042, .0462, .0483}, {.25, .0451, .0409, .0493, .0514}, {.5, .0419, .0376, .0527, .0505}, {.75, .0387, .0376, .0455, .0455}, {1, .0421, .0409, .0397, .0409}},
		forearm: [][5]float64{{0, .0418, .0406, .0406, .0406}, {.18, .0495, .045, .0405, .0405}, {.38, .0454, .042, .0386, .0386}, {.65, .0359, .0336, .0301, .0301}, {.88, .0306, .0294, .0218, .0218}, {1, .0313, .0302, .0213, .0213}},
		delt:    vec{.046, .073, .049}, deltOut: .010, neck: [2]float64{.056, .060}, trap: .037,
		pec: vec{.074, .052, .034}, glute: vec{.072, .076, .061}, foot: .280, palm: 1.14, footWide: 1.08, down: .96,
		crotch: .901, scoop: [3]float64{.078, .018, .058}, hem: .975, sleeve: .96, ease: .0065, in: .013, leg: [2]float64{.0625, .050},
	},
	// Snyder and others, Anthropometry of Infants, Children, and Youths to Age 18 (1977), made for the US government: the 198 children of seven and a half to eight and a half, a little slimmer, the head a little larger.
	"child": {
		tall: 1.28, head: .205, chin: 1.075,
		trunk:    [][4]float64{{.620, .0920, .0640, -.0720}, {.6417, .1094, .0759, -.0859}, {.6668, .1133, .0807, -.0889}, {.6995, .1074, .0857, -.0813}, {.7323, .0997, .0889, -.0727}, {.765, .0979, .0896, -.0706}, {.815, .1044, .0865, -.0718}, {.865, .11, .0859, -.0786}, {.915, .1139, .0809, -.0802}, {.9688, .1108, .0678, -.0808}, {1.003, .0968, .0482, -.0755}, {1.027, .0616, .0265, -.0639}, {1.048, .0421, .0142, -.053}},
		shoulder: vec{.114, .985, -.014}, hip: vec{.064, .645, -.003}, knee: vec{.060, .336, .005}, ankle: vec{.058, .060, -.016},
		upper: .216, fore: .190, hand: .138,
		thigh:   [][5]float64{{0, .0552, .0544, .0597, .0626}, {.12, .0589, .0563, .0626, .0641}, {.3, .0591, .0548, .0644, .0606}, {.5, .0549, .0486, .0603, .0557}, {.72, .0475, .0443, .0506, .0475}, {.88, .0426, .0426, .0426, .0426}, {1, .0403, .0411, .0395, .0395}},
		shin:    [][5]float64{{0, .0426, .0435, .0418, .0418}, {.1, .0395, .0395, .0355, .0452}, {.25, .0399, .0377, .0288, .054}, {.4, .0384, .0354, .0284, .0523}, {.6, .0316, .0283, .0275, .0388}, {.8, .0264, .0247, .0255, .0306}, {.93, .0253, .0253, .0279, .0288}, {1, .027, .027, .0322, .0305}},
		arm:     [][5]float64{{0, .0277, .0277, .0305, .0319}, {.25, .0298, .027, .0325, .0339}, {.5, .028, .0251, .0352, .0338}, {.75, .0263, .0255, .0309, .0309}, {1, .029, .0282, .0274, .0282}},
		forearm: [][5]float64{{0, .0288, .028, .028, .028}, {.18, .0342, .0311, .028, .028}, {.38, .0324, .03, .0275, .0275}, {.65, .0269, .0252, .0226, .0226}, {.88, .0239, .023, .017, .017}, {1, .0248, .0238, .0168, .0168}},
		delt:    vec{.028, .047, .031}, deltOut: .003, neck: [2]float64{.0400, .0425}, trap: .025,
		glute: vec{.055, .056, .046}, foot: .198, palm: 1.04, footWide: 1.05, down: .96,
		crotch: .600, scoop: [3]float64{.082, .004, .054}, hem: .655, sleeve: .30, ease: .0060, in: .004, leg: [2]float64{.047, .043},
	},
	// The dwarf of tales is measured from nobody: a grown man's head, trunk and arms on short legs.
	"dwarf": {
		tall: 1.28, head: .300, chin: .980,
		trunk:    [][4]float64{{.447, .1850, .1260, -.1350}, {.49, .2075, .1433, -.1493}, {.54, .2192, .1755, -.1555}, {.6, .219, .2033, -.1493}, {.66, .218, .208, -.144}, {.72, .221, .1958, -.1498}, {.79, .2342, .1825, -.1685}, {.86, .2325, .1608, -.1788}, {.91, .2004, .1179, -.1699}, {.95, .13, .0725, -.1425}, {.98, .0867, .0432, -.1152}},
		shoulder: vec{.230, .876, -.020}, hip: vec{.112, .50, -.004}, knee: vec{.116, .275, .010}, ankle: vec{.114, .070, -.022},
		upper: .205, fore: .180, hand: .205,
		thigh:   [][5]float64{{0, .1092, .1181, .1154, .1195}, {.15, .1133, .1171, .1174, .1174}, {.4, .1051, .098, .1093, .103}, {.7, .0882, .0817, .0882, .0839}, {.9, .0808, .0797, .0764, .0764}, {1, .0776, .0787, .0743, .0743}},
		shin:    [][5]float64{{0, .0794, .0805, .076, .076}, {.12, .0771, .0771, .0661, .0837}, {.35, .0781, .0727, .0588, .0962}, {.55, .07, .0636, .0541, .0849}, {.78, .0546, .0504, .0473, .0609}, {.93, .0481, .0481, .0481, .0523}, {1, .0502, .0502, .0544, .0544}},
		arm:     [][5]float64{{0, .0596, .0575, .0655, .0675}, {.25, .0635, .0575, .0705, .0724}, {.5, .0596, .0536, .0734, .0695}, {.78, .0536, .0507, .0597, .0587}, {1, .0527, .0518, .0507, .0518}},
		forearm: [][5]float64{{0, .0555, .0545, .0545, .0545}, {.2, .0658, .0610, .0550, .0550}, {.42, .0651, .0599, .0547, .0547}, {.68, .0553, .0519, .0464, .0464}, {.88, .0491, .0467, .0365, .0365}, {1, .0510, .0485, .0361, .0361}},
		delt:    vec{.062, .078, .064}, deltOut: .006, neck: [2]float64{.068, .071}, trap: .052,
		pec: vec{.100, .064, .040}, glute: vec{.092, .078, .056}, foot: .250, palm: 1.30, footWide: 1.5, down: .96,
		crotch: .385, scoop: [3]float64{.122, -.016, .060}, hem: .535, sleeve: .96, ease: .0090, in: .003, leg: [2]float64{.081, .070},
	},
}

// A build is how much larger than those of the slim a figure's measures are.
type build struct {
	shoulder, chestWide, chestDeep, waistWide, waistDeep, hipWide, hipDeep, thigh, knee, calf, ankle, arm, forearm, wrist, neck float64
}

// heroicHead is how large the head of a heroic figure is for that of a natural one.
const heroicHead = .94

// builds are the means of ANSUR II over those of its slim people, each as a share of the stature: a body mass index of 23 to 26; one of 26 to 31 with the chest wide for the waist; and one over 33. The heroic one is drawn, not measured.
var builds = map[string]map[bool]build{
	"slim": {true: {1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, false: {1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}},
	"average": {
		true:  {1.012, 1.052, 1.108, 1.109, 1.139, 1.074, 1.105, 1.109, 1.094, 1.076, 1.052, 1.114, 1.067, 1.033, 1.047},
		false: {1.017, 1.037, 1.103, 1.086, 1.113, 1.047, 1.103, 1.108, 1.078, 1.071, 1.044, 1.106, 1.065, 1.025, 1.052},
	},
	"broad": {
		true:  {1.025, 1.117, 1.254, 1.150, 1.200, 1.121, 1.186, 1.184, 1.161, 1.137, 1.085, 1.212, 1.123, 1.054, 1.093},
		false: {1.049, 1.082, 1.208, 1.131, 1.157, 1.080, 1.177, 1.188, 1.139, 1.137, 1.087, 1.231, 1.142, 1.056, 1.102},
	},
	"stout": {
		true:  {1.030, 1.163, 1.394, 1.384, 1.566, 1.242, 1.398, 1.339, 1.310, 1.239, 1.137, 1.388, 1.213, 1.103, 1.173},
		false: {1.067, 1.144, 1.366, 1.364, 1.537, 1.200, 1.393, 1.349, 1.262, 1.242, 1.154, 1.336, 1.214, 1.105, 1.200},
	},
	"heroic": {
		true:  {1.060, 1.060, 1.090, 1.000, 1.010, 1.030, 1.050, 1.070, 1.050, 1.090, 1.040, 1.160, 1.130, 1.060, 1.060},
		false: {1.200, 1.150, 1.180, 1.030, 1.060, 1.040, 1.080, 1.160, 1.090, 1.160, 1.060, 1.360, 1.250, 1.100, 1.170},
	},
}

// lerp is the value at t of the curve through the points (ts, vs), held beyond its ends.
func lerp(t float64, ts, vs []float64) float64 {
	if t <= ts[0] {
		return vs[0]
	}
	for i := 1; i < len(ts); i++ {
		if t <= ts[i] {
			return vs[i-1] + (vs[i]-vs[i-1])*(t-ts[i-1])/(ts[i]-ts[i-1])
		}
	}
	return vs[len(vs)-1]
}

// closer is the rows of a trunk with two more between each pair, on the curve through them, so that what is laid on it finds its surface.
func closer(rows [][4]float64) [][4]float64 {
	out := make([][4]float64, 0, 3*len(rows))
	for i, c := range rows[1:] {
		b := rows[i]
		a, d := rows[max(i-1, 0)], rows[min(i+2, len(rows)-1)]
		for _, t := range []float64{0, 1. / 3, 2. / 3} {
			var r [4]float64
			for k := range r {
				r[k] = curve(a[k], b[k], c[k], d[k], t)
			}
			out = append(out, r)
		}
	}
	out = append(out, rows[len(rows)-1])
	// The middle of a wide section turns on a gentle line alone, or its sides would ripple.
	for range 5 {
		prev := out[0]
		for i := 1; i < len(out)-1; i++ {
			r, next := out[i], out[i+1]
			move := (prev[2] + prev[3] + next[2] + next[3] - 2*(r[2]+r[3])) / 8
			out[i][2], out[i][3] = r[2]+move, r[3]+move
			prev = r
		}
	}
	return out
}

// stations are the rows of f's trunk that its tube goes through, which bends between them by itself: all but those closer put in, as many close ones would show as rings.
func (f *figure) stations() [][4]float64 {
	var out [][4]float64
	for i := 0; i < len(f.trunk); i += 3 {
		out = append(out, f.trunk[i])
	}
	return out
}

// waist is the height of the narrowest part of f's trunk.
func (f *figure) waist() float64 {
	best := f.trunk[0]
	best[1] = math.Inf(1)
	for _, r := range f.trunk {
		if r[0] > f.hip[1]+.1 && r[0] < f.shoulder[1]-.1 && r[1] < best[1] {
			best = r
		}
	}
	return best[0]
}

// built is f with the build b.
func (f figure) built(b build) figure {
	waist, chest, top := f.waist(), f.shoulder[1]-.10, f.shoulder[1]+.05
	ys := []float64{f.trunk[0][0], f.hip[1] + .03, waist, chest, top}
	wide := []float64{b.thigh, b.hipWide, b.waistWide, b.chestWide, (1 + b.neck) / 2}
	deep := []float64{b.hipDeep, b.hipDeep, b.waistDeep, b.chestDeep, (1 + b.neck) / 2}
	ahead := []float64{.5, .6, .8, .55, .5}
	trunk := make([][4]float64, len(f.trunk))
	for i, r := range f.trunk {
		more := (r[2] - r[3]) * (lerp(r[0], ys, deep) - 1)
		fore := lerp(r[0], ys, ahead)
		trunk[i] = [4]float64{r[0], r[1] * lerp(r[0], ys, wide), r[2] + fore*more, r[3] - (1-fore)*more}
	}
	f.trunk = trunk
	limb := func(rows [][5]float64, ts, ks []float64) [][5]float64 {
		out := make([][5]float64, len(rows))
		for i, r := range rows {
			k := lerp(r[0], ts, ks)
			out[i] = [5]float64{r[0], r[1] * k, r[2] * k, r[3] * k, r[4] * k}
		}
		return out
	}
	elbow := (b.arm + b.forearm) / 2
	f.thigh = limb(f.thigh, []float64{.15, .9}, []float64{b.thigh, b.knee})
	f.shin = limb(f.shin, []float64{0, .27, .9}, []float64{b.knee, b.calf, b.ankle})
	f.arm = limb(f.arm, []float64{.4, 1}, []float64{b.arm, elbow})
	f.forearm = limb(f.forearm, []float64{0, .2, .95}, []float64{elbow, b.forearm, b.wrist})
	f.shoulder[0] *= b.shoulder
	f.hip[0] *= (1 + b.hipWide) / 2
	f.knee[0] *= (1 + b.knee) / 2
	for k := range 3 {
		f.delt[k] *= (1 + b.arm) / 2
		f.glute[k] *= (1 + b.hipDeep) / 2
		f.bust[k] *= (1 + b.chestDeep) / 2
		f.pec[k] *= (1 + b.chestDeep) / 2
	}
	f.neck[0] *= b.neck
	f.neck[1] *= b.neck
	f.trap *= (b.shoulder + b.neck) / 2
	f.leg[0] *= b.knee
	f.leg[1] *= b.calf
	return f
}
