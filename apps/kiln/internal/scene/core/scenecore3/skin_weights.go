package scenecore3

// jointWeight is one (joint, weight) influence in double precision.
type JointWeight struct {
	Joint  uint16  `json:"-" yaml:"-" xml:"-"`
	Weight float64 `json:"-" yaml:"-" xml:"-"`
}
