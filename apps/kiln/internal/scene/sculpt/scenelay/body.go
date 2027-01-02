package scenelay

// BodySpec is what a body changes of its style: who it is and what it wears. A garment it does not name is not worn.
type BodySpec struct {
	// Height is how tall it stands, in metres, and Heads how many of its own heads that is.
	Height *float64 `yaml:"height"`
	Heads  *float64 `yaml:"heads"`
	// Build is how slim or stout it is (BodyBuilds).
	Build string `yaml:"build"`
	// Shirt, Trousers and Shoes are the material or the #rrggbb colour of each, and Sole that of the shoes' soles.
	Shirt    string `yaml:"shirt"`
	Trousers string `yaml:"trousers"`
	Shoes    string `yaml:"shoes"`
	Sole     string `yaml:"sole"`
	// Sleeves and Legs are how much of the arm and the leg the shirt and the trousers cover, 0 to 1.
	Sleeves *float64 `yaml:"sleeves"`
	Legs    *float64 `yaml:"legs"`
}

// BodyStyles are the people a body can be.
var BodyStyles = []string{"woman", "man", "child", "dwarf"}

// BodyBuilds are their builds, all but the last from people measured in those classes.
var BodyBuilds = []string{"slim", "average", "broad", "stout", "heroic"}
