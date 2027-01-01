# The gnome rigged and animated: the rig finds the short legs under the tunic, and hangs the satchel from the hips.
kiln sculpt gnome.sculpt.yaml -o gnome.glb -color-texture 2048 -device auto
kiln rig gnome.glb -o gnome-rig.glb -preview weights.png -view front
for c in idle walk run; do kiln clip $c gnome-rig.glb -sheet $c.png -o gnome-rig.glb; done
