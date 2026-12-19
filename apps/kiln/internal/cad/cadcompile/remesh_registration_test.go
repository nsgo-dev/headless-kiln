package cadcompile_test

// Register the sculpt mesher outside the CAD package. Scene rendering itself uses the CAD triangle BVH.
import _ "github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
