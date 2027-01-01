package clitintmask

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"

// keptFits keeps the fits of kiln rig among kiln's builds, so a second call that only binds a piece or adds the fingers does not measure the figure again.
type keptFits struct{}

func (keptFits) Load(key string) []byte {
	var none struct{}
	data, _ := clicore.OpenContentCache("rig fit", key).Kept(&none)
	return data
}

func (keptFits) Save(key string, data []byte) {
	if len(data) > 0 {
		clicore.OpenContentCache("rig fit", key).Keep(data, struct{}{})
	}
}
