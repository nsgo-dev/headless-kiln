# Concept: match a model to a drawing, a turnaround sheet or a photo

Adds 3 to 6 calls to the recipe that makes the thing (`character`, `creature`, `hard-surface`): measure the picture, put the sizes into the example file, build, compare, let `fit` find the last numbers.

## Front, side or back views

```sh
kiln reference sheet.png -height 0.6 -views front,right -o ref.reference.yaml
```

`-height` is the real height of the subject in metres, `-views` what the sheet shows from left to right (front, back, right, left, top, bottom). It cuts the sheet up and prints for each view the rectangle and the metres per pixel. A pale subject on a pale background loses white parts: `-tolerance 8`. Look at the masks `ref-front.png` once.

Read the sizes off the sheet in pixels: y = (lowest row - row) x metres per pixel, x = (column - middle column) x the same. Put outline, joints of the design and colours into the example, model it standing on y = 0, build, then:

```sh
kiln compare model.glb ref.reference.yaml -o cmp.png
```

While you still shape, `kiln views part.sculpt.yaml -draft -ref ref.reference.yaml -o draft.png` shows the drawing, the model and this comparison beside each other in seconds.

Red sticks out of the drawing, blue is missing; it prints the overlap of each view (IoU, 1 is perfect) and the regions, largest first. Fix the largest first. Compare the built .glb, for a sculpt's .yaml leaves out groups with `surface: separate`, such as hair and clothes. Red and blue in pairs along an arm mean another pose, not another size.

Then the colours: `C1`, `C2` and so on are regions of colour that are missing, extra, of the wrong colour or end in the wrong place, with metres and the primitive or part to edit, such as a beard that ends 3 cm too high. A sheet without colours gets none. What no view shows is named too: look at it yourself.

**Let kiln find the numbers.** For a CAD file name params and how far each may move, in the file's units; four numbers take ten seconds:

```sh
kiln fit part.cad.yaml -ref ref.reference.yaml -vary w:10 -vary h:10 -vary d:8 -o fit.cad.yaml
```

`fit-param-at-bound` means: widen that range and run again. For a sculpt `kiln compare body.sculpt.yaml ref.reference.yaml -suggest` prints a ready `fit` line; keep only the numbers that mean something and look at the result from all sides before you keep it, as it knows nothing but outlines.

## A photo or a perspective drawing

Give at least six points whose place on the object you know, not all in one plane, as `pixel x,y=metres x,y,z`:

```sh
kiln reference photo.png -perspective -point 205,183=-.265,.6,.2025 -point 473,226=.265,.6,.2025 -point 596,180=.265,.6,-.2025 -point 350,150=-.265,.6,-.2025 -point 456,495=.25,.16,.19 -point 228,422=-.25,.16,.19 -point 573,416=.25,.16,-.19 -overlay grid.png -o photo.reference.yaml
```

Sizes unknown? Give edges instead, two or more along each of two or three axes, drawn towards the positive end, one point as the origin and one known length: `-lines x=212,194,471,232,236,424,457,494 -lines y=455,494,457,234,229,420,218,195 -lines z=588,190,475,232,572,416,462,494 -origin 456,495 -scale y=456,495,457,234,0.42`. In `grid.png` the green axis must stand along the uprights and the grid lie on the floor. An error of 2 to 4 pixels is good. Then `compare` and `fit` work as above, seen through that camera.

## Take the colours from the picture

```sh
kiln project model.glb ref.reference.yaml -fill original -o painted.glb
```

This paints the picture onto the model, and `-fill original` keeps the model's own colours where no view reaches. Only worth it at an overlap of .95 or more in the same pose: otherwise skin lands on sleeves, and colours typed into the file look better.

## Good numbers

Hard surface .95 and more in every view; characters .85 front, .8 side with hair and cloth. Above that judge face, proportions and colours by eye: put `cmp.png`, the sheet and `kiln views` side by side.

## What goes wrong

- Everything is shifted up or down: the model does not stand on y = 0; `kiln cad -ground` moves the .glb only, not the file `fit` reads.
- `reference-clipped`: the model is wider or taller than the drawing's rectangle; harmless while you are still far off.
- The sheet shows hanging arms: model them hanging to compare, and set them back to the A-pose before rigging.

Stop at those numbers; the last hundredths are ruffles and loose hair.
