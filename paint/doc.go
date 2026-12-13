// Package paint records 2D drawing as a display list.
//
// A [List] is built once per frame (or per changed subtree) with plain
// method calls: rectangles with rounded corners, paths, strokes, shadows,
// clips, transforms and translucent layers, filled with solid colors,
// gradients or images. Recording does not touch pixels. A backend then
// executes the list: internal/gpu/soft draws it on the CPU into the
// window's frame buffer, and the GPU backend will draw the same list with
// wgpu. Both must produce the same picture up to antialiasing (ADR 0004).
//
// Coordinates are float32 in user space. The list keeps the current
// transform while recording and stores the full user-to-device transform
// and the device-space bounds of every operation, so a backend can skip
// everything outside the region it redraws.
//
// Colors are non-premultiplied sRGB, packed 0xAARRGGBB as in Material
// color utilities. Blending is source-over in sRGB, like browsers and
// Android, so Material 3 colors and their state-layer opacities come out
// as specified.
package paint
