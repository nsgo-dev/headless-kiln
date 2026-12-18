package cli

// The animation commands that live in the internal/animcmd packages, under the names the command table uses.

import (
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/animcmd/animc"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/animcmd/animp"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/animcmd/animq"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/animcmd/animr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/animcmd/anims"
)

var (
	animclampCommand      = fromKit(animc.AnimclampCommand)
	animphaseCommand      = fromKit(animp.AnimphaseCommand)
	animpropCommand       = fromKit(animp.AnimpropCommand)
	animquatfixCommand    = fromKit(animq.AnimquatfixCommand)
	animresampleCommand   = fromKit(animr.AnimresampleCommand)
	animrootmotionCommand = fromKit(animr.AnimrootmotionCommand)
	animstaggerCommand    = fromKit(anims.AnimstaggerCommand)
	animstatCommand       = fromKit(anims.AnimstatCommand)
)
