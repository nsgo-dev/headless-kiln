package cli

import (
	"flag"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// schemaCommand writes the JSON Schema of the scene format kiln reads, which is NSGo Game's built-in scene schema.
var schemaCommand = &command{
	name:    "schema",
	summary: "Write the JSON Schema of the scene format (NSGo Game sceneformat) to stdout",
	define:  defineSchema,
}

func defineSchema(a *app, fs *flag.FlagSet) func(args []string) error {
	return func(args []string) error {
		if len(args) != 0 {
			return usagef("schema takes no arguments, got %d", len(args))
		}
		data, err := sceneSchema()
		if err != nil {
			return err
		}
		_, err = a.stdout.Write(data)
		return err
	}
}

// sceneSchema returns sceneformat's scene schema with no project components, as indented JSON.
func sceneSchema() ([]byte, error) {
	s, err := sceneformat.SceneSchema(nil)
	if err != nil {
		return nil, err
	}
	return s.Marshal()
}
