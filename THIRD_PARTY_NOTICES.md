# Third-party notices

Mago is licensed under the [Apache License 2.0](LICENSE). It contains material from the projects below, under their own terms.

| Where | What | From | License |
|---|---|---|---|
| `theme/internal/mcu` | dynamic color, a port to Go | [Material Color Utilities](https://github.com/material-foundation/material-color-utilities), Google LLC | Apache 2.0, see [NOTICE](theme/internal/mcu/NOTICE) |
| `m3/icons` | icon outlines, converted to Go | [Material Symbols](https://github.com/google/material-design-icons), Google LLC | [Apache 2.0](LICENSE) |
| `internal/platform/xkb/keysyms.go` | names and values of keysyms | `xkbcommon-keysyms.h` of [libxkbcommon](https://github.com/xkbcommon/libxkbcommon) | X11 notices, below |
| `magotest/fonts`, `text/testdata/fonts` | subsets of the Noto fonts, for tests only | [Noto](https://github.com/notofonts) | SIL Open Font License 1.1, see [OFL.txt](magotest/fonts/OFL.txt) |

The Go modules Mago depends on are listed in [go.mod](go.mod) and carry their own licenses. A program made with Mago contains Mago and these modules: distribute it with their notices.

## xkbcommon-keysyms.h

```
Copyright 1987, 1994, 1998  The Open Group

Permission to use, copy, modify, distribute, and sell this software and its
documentation for any purpose is hereby granted without fee, provided that
the above copyright notice appear in all copies and that both that
copyright notice and this permission notice appear in supporting
documentation.

The above copyright notice and this permission notice shall be included
in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS
OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
IN NO EVENT SHALL THE OPEN GROUP BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE,
ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR
OTHER DEALINGS IN THE SOFTWARE.

Except as contained in this notice, the name of The Open Group shall
not be used in advertising or otherwise to promote the sale, use or
other dealings in this Software without prior written authorization
from The Open Group.


Copyright 1987 by Digital Equipment Corporation, Maynard, Massachusetts

                        All Rights Reserved

Permission to use, copy, modify, and distribute this software and its
documentation for any purpose and without fee is hereby granted,
provided that the above copyright notice appear in all copies and that
both that copyright notice and this permission notice appear in
supporting documentation, and that the name of Digital not be
used in advertising or publicity pertaining to distribution of the
software without specific, written prior permission.

DIGITAL DISCLAIMS ALL WARRANTIES WITH REGARD TO THIS SOFTWARE, INCLUDING
ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS, IN NO EVENT SHALL
DIGITAL BE LIABLE FOR ANY SPECIAL, INDIRECT OR CONSEQUENTIAL DAMAGES OR
ANY DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS,
WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION,
ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS
SOFTWARE.
```
