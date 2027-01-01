# piece <name> <kind> [flags]: generate, print the bounds in metres
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -o a/$n.glb 2>&1 | grep 'must be'; test -s a/$n.glb && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
# the palette: sofa, rug border and a vase in petrol; pillow, rug and a vase in rust; ochre and oat beside them
petrol='#2f5a60' rust='#a9502f' ochre='#c08a35' oat='#dccfb4'
piece floor floor -style oak -width 5 -depth 4 -board-width 0.15 -along z -color '#8a5a34'
piece window window -style casement -width 1.5 -height 1.3 -depth 0.16 -frame-color '#f2efe8' -hd
piece curtain curtain -style drapes -width 1.7 -height 2.25 -open 0.85 -wind 0.1 -cloth-color '#d9cdb8' -rod-color '#2f2a26' -trim-color '#2f2a26' -hd -textured
piece sofa sofa -style modern -length 2.2 -fabric velvet -fabric-color $petrol -pillows 4 -pillow-color $rust,$oat,$ochre -pillow-pattern stripes -throw right -throw-color $oat,$rust -leg-color '#6b4630' -textured
piece table coffeetable -style modern -material walnut -top wood -hd -textured
piece lamp floorlamp -style tripod -textured
piece shelf bookshelf -style study -width 1.1 -height 2 -wood-color '#946842' -fill 0.75 -props 0.8 -prop-colors $oat,$petrol,$rust -seed 2 -textured
piece rug rug -style kazak -width 2.6 -depth 1.7 -color '#cbbb9a' -border-color $rust -accent-color $petrol
piece plant houseplant -style monstera -height 1.15 -pot-color $oat
kiln cad living-shell.cad.yaml -o a/shell.glb && kiln texture -auto a/shell.glb -skip '*_paint' -o a/shell.glb
kiln cad living-lid.cad.yaml -o a/lid.glb
kiln cad living-picture.cad.yaml -o a/picture.glb
