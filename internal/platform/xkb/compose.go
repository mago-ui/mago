package xkb

// Compose sequences and dead keys, like libxkbcommon's xkb_compose: the
// Compose file of the user's locale (libX11 format) is a list of keysym
// sequences and what they produce, e.g.
//
//	<dead_acute> <e>        : "é"   eacute
//	<Multi_key> <o> <c>     : "©"   copyright
//
// Dead keys are not special: a dead key is just the first keysym of a
// sequence. The app feeds every pressed keysym to a ComposeState and acts
// on the status it returns.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ComposeTable is a parsed set of Compose sequences.
type ComposeTable struct {
	root  *cnode
	count int
}

type cnode struct {
	next map[uint32]*cnode // nil for a leaf
	str  string
	sym  uint32
}

func (n *cnode) leaf() bool { return n.next == nil }

func (n *cnode) leaves() int {
	if n.leaf() {
		return 1
	}
	c := 0
	for _, ch := range n.next {
		c += ch.leaves()
	}
	return c
}

// ComposeStatus is the state after feeding a keysym.
type ComposeStatus int

// Compose statuses.
const (
	ComposeNothing   ComposeStatus = iota // not in a sequence: handle the key normally
	ComposeComposing                      // inside a sequence: swallow the key
	ComposeComposed                       // sequence complete: insert Result
	ComposeCanceled                       // sequence broken: swallow the key
)

func (s ComposeStatus) String() string {
	return [...]string{"nothing", "composing", "composed", "canceled"}[s]
}

// ComposeState walks a table key by key.
type ComposeState struct {
	t          *ComposeTable
	node, prev *cnode // nil = root
	seq        []uint32
}

// NewState starts at the root.
func (t *ComposeTable) NewState() *ComposeState { return &ComposeState{t: t} }

// Len returns the number of sequences.
func (t *ComposeTable) Len() int { return t.count }

// IsModifier reports whether a keysym is a modifier, which Compose ignores
// (as xkb_keysym_is_modifier).
func IsModifier(s uint32) bool {
	return s >= 0xffe1 && s <= 0xffee || // Shift_L … Hyper_R
		s >= 0xfe01 && s <= 0xfe13 || // ISO_Lock … ISO_Level5_Lock
		s == 0xff7e || s == 0xff7f // Mode_switch, Num_Lock
}

// Feed advances the state by one pressed key's keysym. It returns false if
// the keysym was ignored (a modifier); the status is unchanged then.
func (c *ComposeState) Feed(sym uint32) bool {
	if IsModifier(sym) {
		return false
	}
	from := c.t.root
	if c.node != nil && !c.node.leaf() {
		from = c.node
	}
	if from == c.t.root {
		c.seq = c.seq[:0]
	}
	c.prev = c.node
	c.node = from.next[sym] // nil if no match
	if c.node != nil {
		c.seq = append(c.seq, sym)
	} else {
		c.seq = c.seq[:0]
	}
	return true
}

// Status returns where the state is.
func (c *ComposeState) Status() ComposeStatus {
	switch {
	case c.node == nil && (c.prev == nil || c.prev.leaf()):
		return ComposeNothing
	case c.node == nil:
		return ComposeCanceled
	case c.node.leaf():
		return ComposeComposed
	}
	return ComposeComposing
}

// Result returns the composed string and keysym when the status is
// ComposeComposed. When the table gives only a keysym, the string is its
// character, as in xkb_compose_state_get_utf8.
func (c *ComposeState) Result() (string, uint32) {
	if c.node == nil || !c.node.leaf() {
		return "", 0
	}
	str := c.node.str
	if str == "" {
		if r := Rune(c.node.sym); r != 0 {
			str = string(r)
		}
	}
	return str, c.node.sym
}

// Sequence returns the keysyms of the sequence typed so far.
func (c *ComposeState) Sequence() []uint32 { return c.seq }

// Reset returns to the root.
func (c *ComposeState) Reset() { c.node, c.prev, c.seq = nil, nil, c.seq[:0] }

// --- loading ---------------------------------------------------------------------

// ComposeEnv says where Compose files are found; zero fields are taken
// from the environment like libxkbcommon does.
type ComposeEnv struct {
	Locale    string // LC_ALL, LC_CTYPE, LANG
	Home      string // HOME
	ConfigDir string // XDG_CONFIG_HOME
	SysDir    string // /usr/share/X11/locale
	File      string // XCOMPOSEFILE
}

func (e ComposeEnv) withDefaults() ComposeEnv {
	if e.Locale == "" {
		for _, v := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
			if e.Locale = os.Getenv(v); e.Locale != "" {
				break
			}
		}
		if e.Locale == "" {
			e.Locale = "C"
		}
	}
	if e.Home == "" {
		e.Home = os.Getenv("HOME")
	}
	if e.ConfigDir == "" {
		e.ConfigDir = os.Getenv("XDG_CONFIG_HOME")
		if e.ConfigDir == "" && e.Home != "" {
			e.ConfigDir = filepath.Join(e.Home, ".config")
		}
	}
	if e.SysDir == "" {
		e.SysDir = "/usr/share/X11/locale"
	}
	if e.File == "" {
		e.File = os.Getenv("XCOMPOSEFILE")
	}
	return e
}

// LoadCompose loads the user's Compose file, else the locale's, searched
// in libxkbcommon's order: XCOMPOSEFILE, $XDG_CONFIG_HOME/XCompose,
// ~/.XCompose, then the system file for the locale. It returns the table
// and the path it was read from.
func LoadCompose(env ComposeEnv) (*ComposeTable, string, error) {
	env = env.withDefaults()
	var candidates []string
	if env.File != "" {
		candidates = append(candidates, env.File)
	}
	if env.ConfigDir != "" {
		candidates = append(candidates, filepath.Join(env.ConfigDir, "XCompose"))
	}
	if env.Home != "" {
		candidates = append(candidates, filepath.Join(env.Home, ".XCompose"))
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			t, err := ParseComposeFile(p, env)
			return t, p, err
		}
	}
	p, err := localeComposeFile(env)
	if err != nil {
		return nil, "", err
	}
	t, err := ParseComposeFile(p, env)
	return t, p, err
}

// localeComposeFile finds the system Compose file for a locale through
// locale.alias and compose.dir.
func localeComposeFile(env ComposeEnv) (string, error) {
	loc := env.Locale
	if a := lookupDir(filepath.Join(env.SysDir, "locale.alias"), loc, false); a != "" {
		loc = a
	}
	rel := lookupDir(filepath.Join(env.SysDir, "compose.dir"), loc, true)
	if rel == "" {
		return "", fmt.Errorf("no Compose file for locale %q", env.Locale)
	}
	return filepath.Join(env.SysDir, rel), nil
}

// lookupDir reads "left right" lines. For locale.alias it maps left → right;
// for compose.dir (reverse) it finds the left side (the file) for right.
func lookupDir(path, key string, reverse bool) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		left, right := strings.TrimSuffix(f[0], ":"), f[1]
		if reverse && right == key {
			return left
		}
		if !reverse && left == key {
			return right
		}
	}
	return ""
}

// ParseComposeFile parses a Compose file, following includes.
func ParseComposeFile(path string, env ComposeEnv) (*ComposeTable, error) {
	t := &ComposeTable{root: &cnode{next: map[uint32]*cnode{}}}
	p := &composeParser{t: t, env: env.withDefaults()}
	if err := p.file(path, 0); err != nil {
		return nil, err
	}
	return t, nil
}

// ParseCompose parses Compose text; includes are resolved through env.
func ParseCompose(src string, env ComposeEnv) (*ComposeTable, error) {
	t := &ComposeTable{root: &cnode{next: map[uint32]*cnode{}}}
	p := &composeParser{t: t, env: env.withDefaults()}
	if err := p.text(src, "<buffer>", 0); err != nil {
		return nil, err
	}
	return t, nil
}

type composeParser struct {
	t        *ComposeTable
	env      ComposeEnv
	Warnings []string
}

func (p *composeParser) file(path string, depth int) error {
	if depth > 5 {
		return fmt.Errorf("%s: includes nested too deep", path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return p.text(string(b), path, depth)
}

func (p *composeParser) text(src, name string, depth int) error {
	for n, line := range strings.Split(src, "\n") {
		if err := p.line(line, depth); err != nil {
			return fmt.Errorf("%s:%d: %w", name, n+1, err)
		}
	}
	return nil
}

// line parses one line: an include or a production. Productions with
// unknown keysyms or modifiers are skipped, like libxkbcommon does.
func (p *composeParser) line(s string, depth int) error {
	s = strings.TrimLeft(s, " \t")
	if s == "" || s[0] == '#' {
		return nil
	}
	if rest, ok := strings.CutPrefix(s, "include"); ok {
		str, _, err := composeString(strings.TrimSpace(rest))
		if err != nil {
			return err
		}
		path, err := p.expand(str)
		if err != nil {
			return err
		}
		return p.file(path, depth+1)
	}
	if s[0] != '<' { // modifier specifications ("!", "~", "Ctrl"…) are not supported
		return nil
	}
	colon := -1
	var seq []uint32
	for i := 0; i < len(s); {
		switch c := s[i]; c {
		case ' ', '\t':
			i++
		case '<':
			end := strings.IndexByte(s[i:], '>')
			if end < 0 {
				return fmt.Errorf("unterminated keysym")
			}
			sym, ok := KeysymFromName(s[i+1 : i+end])
			if !ok {
				return nil // unknown keysym: skip the line
			}
			seq = append(seq, sym)
			i += end + 1
		case ':':
			colon = i
			i = len(s)
		default:
			return nil
		}
	}
	if colon < 0 || len(seq) == 0 {
		return nil
	}
	rhs := strings.TrimSpace(s[colon+1:])
	var str string
	var sym uint32
	if strings.HasPrefix(rhs, "\"") {
		var err error
		var rest string
		str, rest, err = composeString(rhs)
		if err != nil {
			return err
		}
		rhs = strings.TrimSpace(rest)
	}
	if rhs != "" && rhs[0] != '#' {
		name := strings.Fields(rhs)[0]
		v, ok := KeysymFromName(name)
		if !ok {
			return nil
		}
		sym = v
	}
	if str == "" && sym == 0 {
		return nil
	}
	p.add(seq, str, sym)
	return nil
}

// add inserts a production. The last definition wins: a sequence that
// extends an existing one replaces it, and a sequence that is a prefix of
// existing ones replaces all of them.
func (p *composeParser) add(seq []uint32, str string, sym uint32) {
	n := p.t.root
	for i, k := range seq {
		child := n.next[k]
		last := i == len(seq)-1
		switch {
		case child == nil:
			child = &cnode{}
			if !last {
				child.next = map[uint32]*cnode{}
			}
			n.next[k] = child
			if last {
				p.t.count++
			}
		case !last && child.leaf(): // an existing shorter sequence: override it
			child.next, child.str, child.sym = map[uint32]*cnode{}, "", 0
			p.t.count--
		case last && !child.leaf(): // a prefix of longer sequences: drop them
			p.t.count -= child.leaves() - 1
			child.next = nil
		}
		n = child
	}
	n.str, n.sym = str, sym
}

// expand resolves %H, %L, %S and %% in an include path.
func (p *composeParser) expand(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case '%':
			b.WriteByte('%')
		case 'H':
			b.WriteString(p.env.Home)
		case 'S':
			b.WriteString(p.env.SysDir)
		case 'L':
			l, err := localeComposeFile(p.env)
			if err != nil {
				return "", err
			}
			b.WriteString(l)
		default:
			return "", fmt.Errorf("unknown %%%c in include", s[i])
		}
	}
	return b.String(), nil
}

// composeString reads a quoted string with escapes (\\, \", octal \123
// and hex \x41; like libX11 and libxkbcommon, \n is just "n") and returns
// it and the rest of the input.
func composeString(s string) (string, string, error) {
	if !strings.HasPrefix(s, "\"") {
		return "", s, fmt.Errorf("string expected")
	}
	var b []byte
	for i := 1; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			return string(b), s[i+1:], nil
		case c == '\\' && i+1 < len(s):
			i++
			switch e := s[i]; {
			case e == 'x' || e == 'X':
				j := i + 1
				for j < len(s) && j < i+3 && isHex(s[j]) {
					j++
				}
				v, _ := strconv.ParseUint(s[i+1:j], 16, 8)
				b = append(b, byte(v))
				i = j - 1
			case e >= '0' && e <= '7':
				j := i
				for j < len(s) && j < i+3 && s[j] >= '0' && s[j] <= '7' {
					j++
				}
				v, _ := strconv.ParseUint(s[i:j], 8, 16)
				b = append(b, byte(v))
				i = j - 1
			default: // \\, \", anything else stands for itself
				b = append(b, e)
			}
		default:
			b = append(b, c)
		}
	}
	return "", "", fmt.Errorf("unterminated string")
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// Entries calls f for every sequence in the table.
func (t *ComposeTable) Entries(f func(seq []uint32, str string, sym uint32)) {
	var walk func(n *cnode, seq []uint32)
	walk = func(n *cnode, seq []uint32) {
		for k, c := range n.next {
			s := slices.Concat(seq, []uint32{k}) // a copy per branch
			if c.leaf() {
				f(s, c.str, c.sym)
			} else {
				walk(c, s)
			}
		}
	}
	walk(t.root, nil)
}

// DeadRune returns a spacing character to show for a dead key or the
// Compose key while a sequence is being typed, or 0.
func DeadRune(s uint32) rune {
	if s == 0xff20 { // Multi_key
		return '·'
	}
	if s >= 0xfe50 && s <= 0xfe63 {
		return []rune("`´^~¯˘˙¨˚˝ˇ¸˛ͺ゛゜.\u0309\u031b/")[s-0xfe50]
	}
	return Rune(s)
}
