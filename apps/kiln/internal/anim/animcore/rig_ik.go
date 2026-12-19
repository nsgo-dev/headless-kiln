package animcore

// FootLockWindow describes one detected stance/contact window for a foot.
type FootLockWindow struct {
	StartFrame int        `json:"startFrame"`
	EndFrame   int        `json:"endFrame"`
	StartTime  float64    `json:"startTime"`
	EndTime    float64    `json:"endTime"`
	Anchor     [3]float64 `json:"anchor"`
}

type RigIKLeg struct {
	Upper  int `json:"-" yaml:"-" xml:"-"`
	Lower  int `json:"-" yaml:"-" xml:"-"`
	Foot   int `json:"-" yaml:"-" xml:"-"`
	Length float32
	Valid  bool
}
