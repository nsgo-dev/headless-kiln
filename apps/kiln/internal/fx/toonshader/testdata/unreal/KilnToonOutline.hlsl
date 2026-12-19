// Kiln toon outline, the Custom expression that build_kiln_toon in kiln_toon.py makes the World Position Offset of M_KilnToonOutline: the vertex pushed kiln_outline_width pixels (at the view's height) along its world normal, at its distance kiln_distance from the camera. Inputs: kiln_normal (world space float3), kiln_distance and kiln_outline_width (float). Output: float3.
// View.ViewToClip[1][1] is the projection's vertical scale, so 2 * distance / (it * view height) is the world size of a pixel at that distance.
float pixel = 2.0 * kiln_distance / max(View.ViewToClip[1][1] * View.ViewSizeAndInvSize.y, 0.0001);
return normalize(kiln_normal) * (kiln_outline_width * pixel);
