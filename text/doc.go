// Package text lays out and edits text: fonts and fallback, shaping,
// bidirectional text, line breaking, ellipsis, hit testing and an editor
// model with undo and IME composition (ADR 0005).
//
// Shaping, script segmentation and font parsing come from go-text
// (a Go port of HarfBuzz); the layout on top of it is Mago's own:
//
//   - bidi with exact embedding levels and rule L2 reordering per line;
//   - line breaking at UAX #14 opportunities, inside words between
//     graphemes when a word does not fit, trailing spaces hanging past
//     the line end;
//   - an explicit fallback chain of families, one per script, per OS;
//   - weights through the axes of variable fonts;
//   - color glyphs: COLRv1 and COLRv0 through a small renderer, PNG
//     bitmaps (CBDT, sbix).
//
// A Layout draws itself into a paint.List; its faces implement paint.Font,
// so backends rasterize and cache glyphs at the device size.
package text
