# piece <name> <kind> [flags]: generate, texture, print the bounds in metres
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -hd -textured -o a/$n.glb 2>&1 | grep 'must be'; test -s a/$n.glb && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
piece desk desk -style scholar -width 1.5
piece chair chair -style tavern
piece armchair armchair -style wingback
piece shelf bookshelf -style library -width 1.4
piece fireplace fireplace -style victorian
piece window window -style casement -width 1.4
piece lantern lantern -style hurricane
piece books book -style stack
kiln cad shell.cad.yaml -o a/shell.glb && kiln texture -auto a/shell.glb -strength 0.4 -o a/shell.glb
