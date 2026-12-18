package text

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/shaping"
)

// Fonts is a font collection: fonts added from memory and, optionally,
// the system's. It picks a face for every character from a chain of
// families: the style's family first, then the fallback chain, one font
// per script (ADR 0005). Fonts is safe for concurrent use.
type Fonts struct {
	mu       sync.Mutex
	fm       *fontscan.FontMap
	fallback []string
	added    int
	shaper   shaping.HarfbuzzShaper
	seg      shaping.Segmenter
	// faces maps a resolved face at a weight to its variant: the shaping
	// face with the weight applied and a separate drawing face.
	faces map[faceKey]*Face
	byFF  map[*font.Face]*Face // shaping face → Face
}

type faceKey struct {
	f      *font.Font
	weight Weight
}

// NewFonts returns an empty collection with the fallback chain of the
// running OS.
func NewFonts() *Fonts {
	return &Fonts{
		fm:       fontscan.NewFontMap(log.New(io.Discard, "", 0)),
		fallback: DefaultFallback(runtime.GOOS),
		faces:    make(map[faceKey]*Face),
		byFF:     make(map[*font.Face]*Face),
	}
}

// Add adds the fonts of a TTF, OTF or TTC file. Added fonts are found by
// their family names, and are tried for characters no family in the chain
// covers.
func (fs *Fonts) Add(data []byte) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.added++
	if err := fs.fm.AddFont(bytes.NewReader(data), fmt.Sprintf("mago:added:%d", fs.added), ""); err != nil {
		return fmt.Errorf("text: %w", err)
	}
	return nil
}

// AddSystem indexes the system's fonts. The index is cached in the user
// cache directory, which makes later calls fast (~30 ms instead of ~1 s).
func (fs *Fonts) AddSystem() error {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if err := fs.fm.UseSystemFonts(filepath.Join(dir, "mago", "fonts")); err != nil {
		return fmt.Errorf("text: system fonts: %w", err)
	}
	return nil
}

// FamilyFor returns the family of the font that draws r in the default
// style, through the fallback chain; ok is false if no font has r, and
// it shows as a box.
func (fs *Fonts) FamilyFor(r rune) (family string, ok bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.query(&Style{})
	ff := fs.fm.ResolveFace(r)
	if ff == nil {
		return "", false
	}
	_, ok = ff.NominalGlyph(r)
	return ff.Font.Describe().Family, ok
}

// SetFallback replaces the fallback chain: families tried, in order,
// after the style's family.
func (fs *Fonts) SetFallback(families ...string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.fallback = append([]string(nil), families...)
}

// DefaultFallback returns the fallback chain for an OS (a GOOS value): the
// UI font, then one font per script. Without an explicit chain fontscan
// takes whatever font covers a character first: Verdana for Latin and
// Japanese MS Gothic for Chinese on Windows 10 (spike 1.4).
func DefaultFallback(goos string) []string {
	switch goos {
	case "windows":
		return []string{"Segoe UI", "Segoe UI Variable", "Nirmala UI", "Leelawadee UI", "Microsoft YaHei UI",
			"Microsoft YaHei", "Yu Gothic UI", "Malgun Gothic", "Segoe UI Emoji", "Segoe UI Symbol", "sans-serif"}
	case "darwin", "ios":
		return []string{"Helvetica Neue", "Geeza Pro", "Kohinoor Devanagari", "Thonburi", "PingFang SC",
			"Hiragino Sans", "Apple SD Gothic Neo", "Apple Color Emoji", "sans-serif"}
	}
	return []string{"Roboto", "Noto Sans", "Noto Sans Arabic", "Noto Sans Hebrew", "Noto Sans Devanagari",
		"Noto Sans Thai", "Noto Sans CJK SC", "Noto Color Emoji", "sans-serif"}
}

// query points the font map at a style. Callers hold fs.mu.
func (fs *Fonts) query(st *Style) {
	fams := make([]string, 0, len(fs.fallback)+1)
	if st.Family != "" {
		fams = append(fams, st.Family)
	}
	fams = append(fams, fs.fallback...)
	aspect := font.Aspect{Weight: font.Weight(st.weight())}
	if st.Italic {
		aspect.Style = font.StyleItalic
	}
	fs.fm.SetQuery(fontscan.Query{Families: fams, Aspect: aspect})
}

// fontmap adapts the font map to the segmenter: it returns, for a rune,
// the shaping face of the chosen font at the style's weight. Callers hold
// fs.mu.
type fontmap struct {
	fs     *Fonts
	weight Weight
}

func (m fontmap) ResolveFace(r rune) *font.Face {
	ff := m.fs.fm.ResolveFace(r)
	if ff == nil {
		return nil
	}
	return m.fs.face(ff, m.weight).shape
}

// face returns the Face of a resolved font at a weight. Callers hold
// fs.mu.
func (fs *Fonts) face(ff *font.Face, w Weight) *Face {
	k := faceKey{ff.Font, w}
	if f := fs.faces[k]; f != nil {
		return f
	}
	f := newFace(ff.Font, w)
	f.family = ff.Font.Describe().Family
	fs.faces[k] = f
	fs.byFF[f.shape] = f
	return f
}

// primary returns the face of the style's first available family, used for
// line metrics, the ellipsis and spaces next to emoji. Callers hold fs.mu
// after query.
func (fs *Fonts) primary(st *Style) *Face {
	ff := fs.fm.ResolveFace(' ')
	if ff == nil {
		return nil
	}
	return fs.face(ff, st.weight())
}
