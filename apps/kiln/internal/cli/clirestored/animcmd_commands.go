package clirestored

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/animcmd/animc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/animcmd/animp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/animcmd/animq"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/animcmd/animr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/animcmd/anims"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
)

var (
	AnimclampCommand      = cliassemble2.FromKit(animc.AnimclampCommand)
	animphaseCommand      = cliassemble2.FromKit(animp.AnimphaseCommand)
	AnimpropCommand       = cliassemble2.FromKit(animp.AnimpropCommand)
	AnimquatfixCommand    = cliassemble2.FromKit(animq.AnimquatfixCommand)
	AnimresampleCommand   = cliassemble2.FromKit(animr.AnimresampleCommand)
	AnimrootmotionCommand = cliassemble2.FromKit(animr.AnimrootmotionCommand)
	AnimstaggerCommand    = cliassemble2.FromKit(anims.AnimstaggerCommand)
	AnimstatCommand       = cliassemble2.FromKit(anims.AnimstatCommand)
)
