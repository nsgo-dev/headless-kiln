package scenecore3

// Vars are values that replace a sculpt or assembly file's own params and seed when it is built, so one file yields many variants.
type Vars struct {
	// Params replace the values of the file's top-level params of the same names; params computed from them follow.
	Params map[string]float64
	// Seed replaces the file's seed when set.
	Seed *int64
	// File and Field are where Params were written, for the diagnostic of a name the file does not declare: Field of File (an assembly part's params), or a command-line flag when File is empty.
	File, Field string
}
