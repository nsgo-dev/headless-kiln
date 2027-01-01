# piece <name> <kind> [flags]: generate, texture, print the bounds in metres
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -hd -textured -o a/$n.glb 2>&1 | grep 'must be'; test -s a/$n.glb && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
piece desk desk -style scholar -width 1.5
piece chair chair -style tavern
piece armchair armchair -style wingback
piece shelf bookshelf -style study -width 1.4 -wood-color '#5a3a24' -props 0.6
piece floor floor -style walnut -width 5 -depth 4 -along z
piece rug rug -style kazak -width 2.4 -depth 1.7 -color '#b8a47c' -border-color '#6b2a26' -accent-color '#33465a'
piece fireplace fireplace -style victorian
piece window window -style casement -width 1.4
piece lantern lantern -style hurricane
piece books book -style stack
kiln cad shell.cad.yaml -o a/shell.glb && kiln texture -auto a/shell.glb -skip '*_paint' -o a/shell.glb
