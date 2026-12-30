# sh forest.sh: the pieces, ground and forest of camp.scene.yaml, about 10 s
mkdir -p a
piece() { n=$1; shift; kiln gen mesh "$@" -hd -o a/$n.glb 2>&1 | grep 'must be'; kiln texture -auto a/$n.glb -o a/$n.glb >/dev/null && echo "$n $(kiln inspect a/$n.glb | head -1)"; }
piece rock rock -type boulder
piece fire bonfire -style camp
piece tent tent -style aframe
piece bedroll sleepingbag -style rolled
piece crate crate
piece lantern lantern -style hurricane
# two trees; their leaves are bare rectangles until they get a cut-out twig, -kind branch for an oak
kiln gen tex foliagecard -kind pine -color1 '#1f3d25' -color2 '#4d7a45' -density 1.6 -o a/twig.png >/dev/null
for s in 1 2; do
  kiln gen mesh tree -style pine -leaf-density 5 -leaf-size 1.4 -seed $s -o a/t.glb >/dev/null 2>&1
  kiln matswap a/t.glb -slot material_2 -color '#ffffff' -basecolor-tex a/twig.png -alpha-mode mask -alpha-cutoff 0.35 -o a/t.glb >/dev/null
  kiln texture -auto a/t.glb -o a/pine$s.glb >/dev/null
done
# ground, and the forest planted on it by the rules of forest.yaml
kiln gen tex forestfloor -style needles -size 1024 -o a/duff.png >/dev/null
kiln gen mesh grid -width 60 -depth 60 -albedo a/duff.png -uv-tile-u 24 -uv-tile-v 24 -o a/g.glb >/dev/null
kiln matswap a/g.glb -normal-tex a/duff_normal.png -o a/ground.glb >/dev/null
kiln scatter a/ground.glb -rules forest.yaml -seed 4 -o a/forest.glb
