# sh forest.sh: the pieces, ground and forest of camp.scene.yaml, about 10 s
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -hd -textured -o a/$n.glb 2>&1 | grep 'must be'; test -s a/$n.glb && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
piece rock rock -type boulder
piece fire bonfire -style camp
piece tent tent -style aframe
piece bedroll sleepingbag -style rolled
piece crate crate
piece lantern lantern -style hurricane
# two trees; -style oak or birch for a leafy wood
for s in 1 2; do kiln gen mesh tree -style pine -seed $s -o a/pine$s.glb >/dev/null; done
# ground, and the forest planted on it by the rules of forest.yaml
kiln gen tex forestfloor -style needles -size 1024 -o a/duff.png >/dev/null
kiln gen mesh grid -width 60 -depth 60 -albedo a/duff.png -uv-tile-u 24 -uv-tile-v 24 -o a/g.glb >/dev/null
kiln matswap a/g.glb -normal-tex a/duff_normal.png -o a/ground.glb >/dev/null
kiln scatter a/ground.glb -rules forest.yaml -seed 4 -o a/forest.glb
