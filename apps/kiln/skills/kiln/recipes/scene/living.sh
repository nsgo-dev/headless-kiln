# piece <name> <kind> [flags]: generate, print the bounds in metres
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -hd -o a/$n.glb 2>&1 | grep 'must be'; test -s a/$n.glb && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
piece window window -style casement -width 1.5 -height 1.3 -depth 0.16 -frame-color '#f2efe8'
piece curtain curtain -style drapes -width 1.7 -height 2.25 -open 0.85 -wind 0.1 -cloth-color '#d9cdb8' -rod-color '#2f2a26' -trim-color '#2f2a26' -textured
piece sofa sofa -style modern -length 2.2 -fabric-color '#3f6f78' -pillow-color '#d08a2e' -leg-color '#7a4a2a' -textured
piece table coffeetable -style modern -material walnut -textured
piece lamp floorlamp -style tripod -textured
piece shelf bookshelf -style study -width 1.1 -height 2 -wood-color '#8a5c38' -fill 0.75 -textured
piece rug rug -style berber -width 2.6 -depth 1.7 -color '#e6dccb' -border-color '#3b4c60'
kiln cad living-shell.cad.yaml -o a/shell.glb && kiln texture -auto a/shell.glb -skip wall_paint,trim_paint -strength 0.4 -o a/shell.glb
kiln cad living-lid.cad.yaml -o a/lid.glb
kiln cad living-picture.cad.yaml -o a/picture.glb
