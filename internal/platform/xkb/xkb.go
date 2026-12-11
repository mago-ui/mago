// Package xkb turns key presses into keysyms and characters using the
// keymap a Wayland compositor sends in wl_keyboard.keymap (XKB text format
// v1, as produced by libxkbcommon), without libxkbcommon.
//
// It covers what an app needs for text input: key types and levels, groups
// (layouts) with wrap/clamp/redirect, virtual modifiers resolved through the
// compat interprets and the modifier map, and the Caps Lock transformation.
// Key actions (what a key does to the modifier state) are not interpreted:
// on Wayland the compositor runs the state machine and sends the resulting
// modifiers and group in wl_keyboard.modifiers.
package xkb

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Keymap is a parsed keymap.
type Keymap struct {
	modNames []string          // 0..7 real modifiers, then virtual ones
	modIndex map[string]int    // name → index
	mapping  []uint32          // per modifier: its mask in modifier-index space
	types    map[string]*kType // by name
	keys     map[uint32]*key   // by XKB keycode (evdev + 8)
	interps  []interp
	keyNames map[string]uint32 // <NAME> → keycode, aliases included
	modmap   map[string]uint32 // <NAME> → real modifier mask
	Layouts  []string          // group names, if given
	groups   int               // number of groups in the keymap
}

type kType struct {
	mods    uint32 // modifier-index bits as written
	mask    uint32 // resolved
	entries []entry
	levels  int
}

type entry struct {
	mods, mask         uint32
	level              int
	preserve, presMask uint32
}

type key struct {
	groups        []group
	modmap        uint32 // real modifiers from modifier_map
	vmods         uint32 // virtualMods=, if explicit
	explicitVmods bool
	rangeAction   int // 0 wrap, 1 clamp, 2 redirect
	redirect      int
}

type group struct {
	typeName string
	typ      *kType
	levels   [][]uint32 // keysyms per level
}

type interp struct {
	sym      uint32
	anySym   bool
	match    int // matchNone…
	mods     uint32
	vmod     int // -1 if none
	levelOne bool
}

const (
	matchNone = iota
	matchAnyOfOrNone
	matchAnyOf
	matchAllOf
	matchExactly
)

var realMods = []string{"Shift", "Lock", "Control", "Mod1", "Mod2", "Mod3", "Mod4", "Mod5"}

const lockMask = 1 << 1

// --- lexer -------------------------------------------------------------------

type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tNum
	tString
	tKeyName
	tPunct
)

type token struct {
	kind tokKind
	s    string
	line int
}

func lex(src string) ([]token, error) {
	var toks []token
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#' || (c == '/' && i+1 < len(src) && src[i+1] == '/'):
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("line %d: unterminated comment", line)
			}
			line += strings.Count(src[i:i+2+end], "\n")
			i += end + 4
		case c == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(src) {
				return nil, fmt.Errorf("line %d: unterminated string", line)
			}
			toks = append(toks, token{tString, src[i+1 : j], line})
			i = j + 1
		case c == '<':
			j := strings.IndexByte(src[i:], '>')
			if j < 0 {
				return nil, fmt.Errorf("line %d: unterminated key name", line)
			}
			toks = append(toks, token{tKeyName, src[i+1 : i+j], line})
			i += j + 1
		case isIdentStart(c):
			j := i
			for j < len(src) && (isIdentStart(src[j]) || isDigit(src[j])) {
				j++
			}
			toks = append(toks, token{tIdent, src[i:j], line})
			i = j
		case isDigit(c):
			j := i
			for j < len(src) && (isDigit(src[j]) || isIdentStart(src[j])) { // 0x1f, 12
				j++
			}
			toks = append(toks, token{tNum, src[i:j], line})
			i = j
		default:
			toks = append(toks, token{tPunct, string(c), line})
			i++
		}
	}
	return append(toks, token{tEOF, "", line}), nil
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// --- parser --------------------------------------------------------------------

type parser struct {
	toks []token
	pos  int
	km   *Keymap
	// interpret defaults set by "interpret.field= value;"
	defLevelOne bool
}

func (p *parser) peek() token { return p.toks[p.pos] }
func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tEOF {
		p.pos++
	}
	return t
}
func (p *parser) is(s string) bool {
	t := p.peek()
	return t.kind != tString && t.kind != tKeyName && t.s == s
}
func (p *parser) accept(s string) bool {
	if p.is(s) {
		p.pos++
		return true
	}
	return false
}
func (p *parser) expect(s string) error {
	if !p.accept(s) {
		t := p.peek()
		return fmt.Errorf("line %d: expected %q, got %q", t.line, s, t.s)
	}
	return nil
}

// skipStatement skips to the end of the current statement, over nested
// braces, brackets and parentheses.
func (p *parser) skipStatement() error {
	depth := 0
	for {
		t := p.next()
		switch {
		case t.kind == tEOF:
			return fmt.Errorf("unexpected end of keymap")
		case t.kind != tPunct:
		case t.s == "{" || t.s == "[" || t.s == "(":
			depth++
		case t.s == "}" || t.s == "]" || t.s == ")":
			if depth == 0 { // end of the enclosing block: leave it to the caller
				p.pos--
				return nil
			}
			depth--
		case t.s == ";" && depth == 0:
			return nil
		}
	}
}

// Parse reads a keymap in XKB text format v1.
func Parse(src string) (*Keymap, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	km := &Keymap{
		modIndex: map[string]int{},
		types:    map[string]*kType{},
		keys:     map[uint32]*key{},
		keyNames: map[string]uint32{},
		modmap:   map[string]uint32{},
	}
	for i, n := range realMods {
		km.addMod(n)
		km.mapping[i] = 1 << i
	}
	p := &parser{toks: toks, km: km}
	if err := p.keymap(); err != nil {
		return nil, err
	}
	km.resolve()
	return km, nil
}

func (km *Keymap) addMod(name string) int {
	if i, ok := km.modIndex[strings.ToLower(name)]; ok {
		return i
	}
	km.modNames = append(km.modNames, name)
	km.mapping = append(km.mapping, 0)
	i := len(km.modNames) - 1
	km.modIndex[strings.ToLower(name)] = i
	return i
}

func (p *parser) keymap() error {
	for p.peek().kind == tIdent && isFlag(p.peek().s) {
		p.next()
	}
	if !p.accept("xkb_keymap") {
		// A bare section list is accepted too.
		return p.sections("")
	}
	if p.peek().kind == tString {
		p.next()
	}
	if err := p.expect("{"); err != nil {
		return err
	}
	if err := p.sections("}"); err != nil {
		return err
	}
	p.accept("}")
	p.accept(";")
	return nil
}

func isFlag(s string) bool {
	switch s {
	case "default", "partial", "hidden", "alphanumeric_keys", "modifier_keys",
		"keypad_keys", "function_keys", "alternate_group":
		return true
	}
	return false
}

func (p *parser) sections(end string) error {
	for {
		t := p.peek()
		if t.kind == tEOF || (end != "" && p.is(end)) {
			return nil
		}
		for p.peek().kind == tIdent && isFlag(p.peek().s) {
			p.next()
		}
		name := p.next()
		if p.peek().kind == tString {
			p.next()
		}
		if err := p.expect("{"); err != nil {
			return err
		}
		var err error
		switch name.s {
		case "xkb_keycodes":
			err = p.block(p.keycodeStmt)
		case "xkb_types":
			err = p.block(p.typesStmt)
		case "xkb_compatibility", "xkb_compatibility_map", "xkb_compat":
			err = p.block(p.compatStmt)
		case "xkb_symbols":
			err = p.block(p.symbolsStmt)
		default: // xkb_geometry and others
			err = p.block(func() error { return p.skipStatement() })
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name.s, err)
		}
		p.accept(";")
	}
}

// block runs stmt until the closing brace, which it consumes.
func (p *parser) block(stmt func() error) error {
	for !p.accept("}") {
		if p.peek().kind == tEOF {
			return fmt.Errorf("unexpected end of keymap")
		}
		if p.accept(";") {
			continue
		}
		if err := stmt(); err != nil {
			return err
		}
	}
	return nil
}

func (p *parser) keycodeStmt() error {
	t := p.peek()
	switch {
	case t.kind == tKeyName:
		p.next()
		if err := p.expect("="); err != nil {
			return err
		}
		n, err := strconv.ParseUint(p.next().s, 0, 32)
		if err != nil {
			return fmt.Errorf("line %d: keycode: %w", t.line, err)
		}
		p.km.keyNames[t.s] = uint32(n)
	case p.accept("alias"):
		a := p.next().s
		if err := p.expect("="); err != nil {
			return err
		}
		b := p.next().s
		if code, ok := p.km.keyNames[b]; ok {
			p.km.keyNames[a] = code
		}
	}
	return p.skipStatement()
}

func (p *parser) virtualMods() error {
	for {
		name := p.next()
		if name.kind != tIdent {
			return fmt.Errorf("line %d: modifier name expected", name.line)
		}
		i := p.km.addMod(name.s)
		if p.accept("=") {
			m, err := p.modMask()
			if err != nil {
				return err
			}
			p.km.mapping[i] = m
		}
		if !p.accept(",") {
			return p.skipStatement()
		}
	}
}

// modMask parses "Shift+Lock", "none", "all", "0x4000" in modifier-index space.
func (p *parser) modMask() (uint32, error) {
	var m uint32
	for {
		t := p.next()
		switch {
		case t.kind == tNum:
			v, err := strconv.ParseUint(t.s, 0, 32)
			if err != nil {
				return 0, err
			}
			m |= uint32(v)
		case strings.EqualFold(t.s, "none"):
		case strings.EqualFold(t.s, "all"):
			m = ^uint32(0)
		case t.kind == tIdent:
			i, ok := p.km.modIndex[strings.ToLower(t.s)]
			if !ok {
				return 0, fmt.Errorf("line %d: unknown modifier %q", t.line, t.s)
			}
			m |= 1 << i
		default:
			return 0, fmt.Errorf("line %d: modifier expected, got %q", t.line, t.s)
		}
		if !p.accept("+") && !p.accept("|") {
			return m, nil
		}
	}
}

func (p *parser) typesStmt() error {
	switch {
	case p.accept("virtual_modifiers"):
		return p.virtualMods()
	case p.accept("type"):
		name := p.next().s
		t := &kType{}
		if err := p.expect("{"); err != nil {
			return err
		}
		err := p.block(func() error {
			field := strings.ToLower(p.next().s)
			var idx uint32
			if p.accept("[") {
				var err error
				if field == "level_name" {
					p.next()
				} else if idx, err = p.modMask(); err != nil {
					return err
				}
				if err := p.expect("]"); err != nil {
					return err
				}
			}
			if err := p.expect("="); err != nil {
				return err
			}
			switch field {
			case "modifiers":
				m, err := p.modMask()
				if err != nil {
					return err
				}
				t.mods = m
			case "map":
				lv, err := parseLevel(p.next().s)
				if err != nil {
					return err
				}
				t.setEntry(idx, func(e *entry) { e.level = lv })
				t.levels = max(t.levels, lv+1)
			case "preserve":
				m, err := p.modMask()
				if err != nil {
					return err
				}
				t.setEntry(idx, func(e *entry) { e.preserve = m })
			}
			return p.skipStatement()
		})
		if err != nil {
			return err
		}
		t.levels = max(t.levels, 1)
		p.km.types[name] = t
		return p.skipStatement()
	}
	return p.skipStatement()
}

func (t *kType) setEntry(mods uint32, f func(*entry)) {
	for i := range t.entries {
		if t.entries[i].mods == mods {
			f(&t.entries[i])
			return
		}
	}
	t.entries = append(t.entries, entry{mods: mods})
	f(&t.entries[len(t.entries)-1])
}

// parseLevel parses "2" or "Level2" into a 0-based level.
func parseLevel(s string) (int, error) {
	s = strings.TrimPrefix(strings.ToLower(s), "level")
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("bad level %q", s)
	}
	return n - 1, nil
}

func (p *parser) compatStmt() error {
	switch {
	case p.accept("virtual_modifiers"):
		return p.virtualMods()
	case p.is("interpret") && p.toks[p.pos+1].s == ".":
		p.pos += 2
		field := strings.ToLower(p.next().s)
		if p.accept("=") && field == "usemodmapmods" {
			v := strings.ToLower(p.next().s)
			p.defLevelOne = v == "level1" || v == "levelone"
		}
		return p.skipStatement()
	case p.accept("interpret"):
		in := interp{vmod: -1, match: matchAnyOfOrNone, mods: ^uint32(0), levelOne: p.defLevelOne}
		t := p.next()
		switch {
		case strings.EqualFold(t.s, "Any") || strings.EqualFold(t.s, "NoSymbol"):
			in.anySym = true
		default:
			sym, err := keysymToken(t)
			if err != nil {
				return err
			}
			in.sym = sym
		}
		if p.accept("+") {
			cond := strings.ToLower(p.next().s)
			in.match = map[string]int{"noneof": matchNone, "anyofornone": matchAnyOfOrNone,
				"anyof": matchAnyOf, "allof": matchAllOf, "exactly": matchExactly}[cond]
			if err := p.expect("("); err != nil {
				return err
			}
			m, err := p.modMask()
			if err != nil {
				return err
			}
			in.mods = m
			if err := p.expect(")"); err != nil {
				return err
			}
		}
		if err := p.expect("{"); err != nil {
			return err
		}
		err := p.block(func() error {
			field := strings.ToLower(p.next().s)
			if !p.accept("=") {
				return p.skipStatement()
			}
			switch field {
			case "virtualmodifier", "virtualmod":
				name := p.next().s
				i, ok := p.km.modIndex[strings.ToLower(name)]
				if !ok {
					return fmt.Errorf("unknown virtual modifier %q", name)
				}
				in.vmod = i
			case "usemodmapmods", "usemodmap":
				v := strings.ToLower(p.next().s)
				in.levelOne = v == "level1" || v == "levelone"
			}
			return p.skipStatement()
		})
		if err != nil {
			return err
		}
		p.km.interps = append(p.km.interps, in)
		return p.skipStatement()
	}
	return p.skipStatement()
}

func (p *parser) symbolsStmt() error {
	switch {
	case p.accept("name"):
		if p.accept("[") {
			g, err := parseGroup(p.next().s)
			if err != nil {
				return err
			}
			if err := p.expect("]"); err != nil {
				return err
			}
			if err := p.expect("="); err != nil {
				return err
			}
			for len(p.km.Layouts) <= g {
				p.km.Layouts = append(p.km.Layouts, "")
			}
			p.km.Layouts[g] = p.next().s
		}
		return p.skipStatement()
	case p.accept("virtual_modifiers"):
		return p.virtualMods()
	case p.accept("modifier_map"), p.accept("modmap"), p.accept("mod_map"):
		name := p.next().s
		var bit uint32
		for i, n := range realMods {
			if strings.EqualFold(n, name) {
				bit = 1 << i
			}
		}
		if bit == 0 {
			return fmt.Errorf("modifier_map: %q is not a real modifier", name)
		}
		if err := p.expect("{"); err != nil {
			return err
		}
		for !p.accept("}") {
			t := p.next()
			switch t.kind {
			case tKeyName:
				p.km.modmap[t.s] |= bit
			case tIdent, tNum: // a keysym: the key that has it at level 1
				if sym, err := keysymToken(t); err == nil {
					p.km.modmapSym(sym, bit)
				}
			case tEOF:
				return fmt.Errorf("unexpected end of keymap")
			}
			p.accept(",")
		}
		return p.skipStatement()
	case p.accept("key"):
		name := p.next()
		if name.kind != tKeyName {
			return fmt.Errorf("line %d: key name expected", name.line)
		}
		k, err := p.keyBody()
		if err != nil {
			return fmt.Errorf("key <%s>: %w", name.s, err)
		}
		if code, ok := p.km.keyNames[name.s]; ok {
			p.km.keys[code] = k
		}
		return p.skipStatement()
	}
	return p.skipStatement()
}

// modmapSym records a keysym entry of modifier_map; it is applied after
// all keys are read.
func (km *Keymap) modmapSym(sym uint32, bit uint32) {
	km.modmap["\x00"+strconv.FormatUint(uint64(sym), 16)] |= bit
}

func parseGroup(s string) (int, error) {
	s = strings.TrimPrefix(strings.ToLower(s), "group")
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("bad group %q", s)
	}
	return n - 1, nil
}

func (p *parser) keyBody() (*key, error) {
	k := &key{}
	if err := p.expect("{"); err != nil {
		return nil, err
	}
	nextGroup := 0
	defType := ""
	grp := func(i int) *group {
		for len(k.groups) <= i {
			k.groups = append(k.groups, group{})
		}
		return &k.groups[i]
	}
	for !p.accept("}") {
		if p.peek().kind == tEOF {
			return nil, fmt.Errorf("unexpected end of keymap")
		}
		if p.accept(",") {
			continue
		}
		if p.is("[") { // shorthand: the next group's symbols
			levels, err := p.symbolList()
			if err != nil {
				return nil, err
			}
			grp(nextGroup).levels = levels
			nextGroup++
			continue
		}
		field := strings.ToLower(p.next().s)
		gi := -1
		if p.accept("[") {
			g, err := parseGroup(p.next().s)
			if err != nil {
				return nil, err
			}
			gi = g
			if err := p.expect("]"); err != nil {
				return nil, err
			}
		}
		if !p.accept("=") {
			// e.g. "groupsWrap" without a value
			switch field {
			case "groupswrap", "wrapgroups":
				k.rangeAction = 0
			case "groupsclamp", "clampgroups":
				k.rangeAction = 1
			}
			continue
		}
		switch field {
		case "type":
			name := p.next().s
			if gi < 0 {
				defType = name // every group without its own type
			} else {
				grp(gi).typeName = name
			}
		case "symbols":
			levels, err := p.symbolList()
			if err != nil {
				return nil, err
			}
			if gi < 0 {
				gi = nextGroup
			}
			grp(gi).levels = levels
			nextGroup = gi + 1
		case "virtualmods", "vmods":
			m, err := p.modMask()
			if err != nil {
				return nil, err
			}
			k.vmods, k.explicitVmods = m, true
		case "groupswrap", "wrapgroups":
			p.next()
			k.rangeAction = 0
		case "groupsclamp", "clampgroups":
			p.next()
			k.rangeAction = 1
		case "groupsredirect", "redirectgroups":
			g, err := parseGroup(p.next().s)
			if err != nil {
				return nil, err
			}
			k.rangeAction, k.redirect = 2, g
		default: // actions, repeat, overlays…
			if err := p.skipValue(); err != nil {
				return nil, err
			}
		}
	}
	for i := range k.groups {
		if k.groups[i].typeName == "" {
			k.groups[i].typeName = defType
		}
	}
	return k, nil
}

// skipValue skips one value inside a key body: up to a top-level ',' or '}'.
func (p *parser) skipValue() error {
	depth := 0
	for {
		t := p.peek()
		switch {
		case t.kind == tEOF:
			return fmt.Errorf("unexpected end of keymap")
		case t.kind == tPunct && (t.s == "[" || t.s == "(" || t.s == "{"):
			depth++
		case t.kind == tPunct && (t.s == "]" || t.s == ")" || t.s == "}"):
			if depth == 0 {
				return nil
			}
			depth--
		case t.kind == tPunct && t.s == "," && depth == 0:
			return nil
		}
		p.next()
	}
}

// symbolList parses "[ a, b, { c, d }, NoSymbol ]".
func (p *parser) symbolList() ([][]uint32, error) {
	if err := p.expect("["); err != nil {
		return nil, err
	}
	var levels [][]uint32
	for !p.accept("]") {
		if p.accept(",") {
			continue
		}
		var syms []uint32
		if p.accept("{") {
			for !p.accept("}") {
				if p.accept(",") {
					continue
				}
				s, err := keysymToken(p.next())
				if err != nil {
					return nil, err
				}
				syms = append(syms, s)
			}
		} else {
			s, err := keysymToken(p.next())
			if err != nil {
				return nil, err
			}
			syms = []uint32{s}
		}
		// NoSymbol alone means an empty level.
		if len(syms) == 1 && syms[0] == 0 {
			syms = nil
		}
		levels = append(levels, syms)
	}
	return levels, nil
}

// keysymToken reads a keysym written as a name, a single digit (the digit's
// keysym) or a number.
func keysymToken(t token) (uint32, error) {
	switch t.kind {
	case tIdent:
		if v, ok := KeysymFromName(t.s); ok {
			return v, nil
		}
		return 0, fmt.Errorf("line %d: unknown keysym %q", t.line, t.s)
	case tNum:
		if len(t.s) == 1 {
			return uint32(t.s[0]), nil // "1" is the keysym 1 (0x31)
		}
		v, err := strconv.ParseUint(t.s, 0, 32)
		if err != nil {
			return 0, fmt.Errorf("line %d: keysym %q: %w", t.line, t.s, err)
		}
		return uint32(v), nil
	}
	return 0, fmt.Errorf("line %d: keysym expected, got %q", t.line, t.s)
}

// KeysymFromName looks a keysym up by name, including "U0442" and "0x…".
func KeysymFromName(name string) (uint32, bool) {
	if v, ok := keysymNames[name]; ok {
		return v, true
	}
	if len(name) > 1 && (name[0] == 'U' || name[0] == 'u') {
		if v, err := strconv.ParseUint(name[1:], 16, 32); err == nil && v <= 0x10ffff {
			if v < 0x100 && (v >= 0x20 && v < 0x7f || v >= 0xa0) {
				return uint32(v), true
			}
			return 0x1000000 | uint32(v), true
		}
	}
	if strings.HasPrefix(name, "0x") {
		if v, err := strconv.ParseUint(name[2:], 16, 32); err == nil {
			return uint32(v), true
		}
	}
	return 0, false
}

// --- derived fields -------------------------------------------------------------

func (km *Keymap) resolve() {
	// modifier_map entries given by key name or by keysym.
	var bySym map[uint32]uint32
	for name, bits := range km.modmap {
		if strings.HasPrefix(name, "\x00") {
			if bySym == nil {
				bySym = map[uint32]uint32{}
			}
			v, _ := strconv.ParseUint(name[1:], 16, 32)
			bySym[uint32(v)] = bits
		}
	}
	for name, bits := range km.modmap {
		if code, ok := km.keyNames[name]; ok {
			if k := km.keys[code]; k != nil {
				k.modmap |= bits
			}
		}
	}
	if bySym != nil {
		for _, k := range km.keys {
			if len(k.groups) > 0 && len(k.groups[0].levels) > 0 && len(k.groups[0].levels[0]) > 0 {
				k.modmap |= bySym[k.groups[0].levels[0][0]]
			}
		}
	}

	// Key types: explicit, else chosen from the symbols like xkbcomp does.
	for _, k := range km.keys {
		km.groups = max(km.groups, len(k.groups))
		for i := range k.groups {
			g := &k.groups[i]
			if g.typeName == "" {
				g.typeName = automaticType(g.levels)
			}
			g.typ = km.types[g.typeName]
			if g.typ == nil {
				g.typ = &kType{levels: 1}
			}
		}
	}

	// Virtual modifiers of each key from the compat interprets, then the
	// real modifiers each virtual modifier stands for.
	for _, k := range km.keys {
		if !k.explicitVmods {
			k.vmods = km.interpVmods(k)
		}
		for i := len(realMods); i < len(km.modNames); i++ {
			if k.vmods&(1<<i) != 0 {
				km.mapping[i] |= k.modmap
			}
		}
	}

	resolve := func(m uint32) uint32 {
		var r uint32
		for i := range km.modNames {
			if m&(1<<i) != 0 {
				r |= km.mapping[i]
			}
		}
		return r
	}
	for _, t := range km.types {
		t.mask = resolve(t.mods)
		for i := range t.entries {
			e := &t.entries[i]
			e.mask = resolve(e.mods) & t.mask
			e.presMask = resolve(e.preserve)
		}
	}
}

func (km *Keymap) interpVmods(k *key) uint32 {
	var vm uint32
	for gi, g := range k.groups {
		for li, syms := range g.levels {
			if len(syms) != 1 {
				continue
			}
			in := km.findInterp(syms[0], k.modmap, li)
			if in == nil || in.vmod < 0 {
				continue
			}
			if (gi == 0 && li == 0) || !in.levelOne {
				vm |= 1 << in.vmod
			}
		}
	}
	return vm
}

func (km *Keymap) findInterp(sym, modmap uint32, level int) *interp {
	for i := range km.interps {
		in := &km.interps[i]
		if !in.anySym && in.sym != sym {
			continue
		}
		mods := modmap
		if in.levelOne && level != 0 {
			mods = 0
		}
		var ok bool
		switch in.match {
		case matchNone:
			ok = in.mods&mods == 0
		case matchAnyOfOrNone:
			ok = mods == 0 || in.mods&mods != 0
		case matchAnyOf:
			ok = in.mods&mods != 0
		case matchAllOf:
			ok = in.mods&mods == in.mods
		case matchExactly:
			ok = in.mods == mods
		}
		if ok {
			return in
		}
	}
	return nil
}

func automaticType(levels [][]uint32) string {
	sym := func(i int) uint32 {
		if i < len(levels) && len(levels[i]) > 0 {
			return levels[i][0]
		}
		return 0
	}
	switch w := len(levels); {
	case w <= 1:
		return "ONE_LEVEL"
	case w == 2:
		if sym(0) != 0 && sym(1) != 0 && isLower(sym(0)) && isUpper(sym(1)) {
			return "ALPHABETIC"
		}
		if isKeypad(sym(0)) || isKeypad(sym(1)) {
			return "KEYPAD"
		}
		return "TWO_LEVEL"
	case w <= 4:
		if sym(0) != 0 && sym(1) != 0 && isLower(sym(0)) && isUpper(sym(1)) {
			if isLower(sym(2)) && isUpper(sym(3)) {
				return "FOUR_LEVEL_ALPHABETIC"
			}
			return "FOUR_LEVEL_SEMIALPHABETIC"
		}
		if isKeypad(sym(0)) || isKeypad(sym(1)) {
			return "FOUR_LEVEL_KEYPAD"
		}
		return "FOUR_LEVEL"
	}
	return ""
}

func isKeypad(s uint32) bool { return s >= 0xff80 && s <= 0xffbd }

func isLower(s uint32) bool {
	r := Rune(s)
	return r != 0 && unicode.IsLower(r) && unicode.ToUpper(r) != r
}

func isUpper(s uint32) bool {
	r := Rune(s)
	return r != 0 && (unicode.IsUpper(r) || unicode.IsTitle(r)) && unicode.ToLower(r) != r
}

// --- lookup ---------------------------------------------------------------------

// State is the modifier and group state from wl_keyboard.modifiers.
type State struct {
	Depressed, Latched, Locked uint32
	Group                      uint32 // effective group
}

// Keysym returns the keysym of an XKB keycode (evdev code + 8), or 0.
// It applies the Caps Lock transformation like xkb_state_key_get_one_sym.
func (km *Keymap) Keysym(code uint32, st State) uint32 {
	k := km.keys[code]
	if k == nil || len(k.groups) == 0 {
		return 0
	}
	// The state's group is first wrapped into the keymap's groups (as
	// xkb_state_update_mask does), then into the key's own.
	gi := int(st.Group) % km.groups
	if n := len(k.groups); gi >= n {
		switch k.rangeAction {
		case 1:
			gi = n - 1
		case 2:
			gi = k.redirect
			if gi >= n {
				gi = 0
			}
		default:
			gi %= n
		}
	}
	g := &k.groups[gi]
	mods := st.Depressed | st.Latched | st.Locked
	active := mods & g.typ.mask
	level := 0
	consumed := g.typ.mask
	for _, e := range g.typ.entries {
		if e.mods != 0 && e.mask == 0 { // maps to unbound virtual modifiers
			continue
		}
		if e.mask == active {
			level = e.level
			consumed &^= e.presMask
			break
		}
	}
	if level >= len(g.levels) || len(g.levels[level]) != 1 {
		return 0
	}
	sym := g.levels[level][0]
	if mods&lockMask != 0 && consumed&lockMask == 0 {
		sym = ToUpper(sym)
	}
	return sym
}

// ModIndex returns the index of a modifier by name, or -1.
func (km *Keymap) ModIndex(name string) int {
	if i, ok := km.modIndex[strings.ToLower(name)]; ok {
		return i
	}
	return -1
}

// Rune returns the character a keysym types, or 0 (like xkb_keysym_to_utf32).
func Rune(s uint32) rune {
	switch {
	case s >= 0x20 && s <= 0x7e, s >= 0xa0 && s <= 0xff:
		return rune(s)
	case s >= 0x1000000 && s <= 0x110ffff:
		r := rune(s - 0x1000000)
		if r >= 0xd800 && r <= 0xdfff {
			return 0
		}
		return r
	case s >= 0xff08 && s <= 0xff0b, s == 0xff0d, s == 0xff1b, s == 0xffff,
		s == 0xff89, s == 0xff8d, s >= 0xffaa && s <= 0xffb9, s == 0xffbd:
		return rune(s & 0x7f) // BackSpace, Tab, Return, Escape, Delete, keypad
	case s == 0xff80:
		return ' ' // KP_Space
	}
	if r, ok := runeFixups[s]; ok {
		return r
	}
	return legacyRunes[s]
}

// runeFixups are keysyms whose character in xkbcommon's own table differs
// from the comment in xkbcommon-keysyms.h.
var runeFixups = map[uint32]rune{
	0xabc: 0x27e8, // leftanglebracket
	0xabe: 0x27e9, // rightanglebracket
}

// ToUpper returns the uppercase keysym, or s.
func ToUpper(s uint32) uint32 {
	// xkbcommon maps ß to ẞ and back (Unicode has no simple uppercase ß).
	switch s {
	case 0xdf:
		return 0x1001e9e
	case 0x1001e9e:
		return 0xdf
	}
	r := Rune(s)
	if r == 0 || s >= 0xff00 && s <= 0xffff {
		return s
	}
	u := unicode.ToUpper(r)
	if u == r {
		return s
	}
	return keysymOf(u, s >= 0x1000000)
}

// runeKeysyms is the reverse of legacyRunes, preferring the lowest keysym.
var runeKeysyms = sync.OnceValue(func() map[rune]uint32 {
	m := make(map[rune]uint32, len(legacyRunes))
	for s, r := range legacyRunes {
		if old, ok := m[r]; !ok || s < old {
			m[r] = s
		}
	}
	return m
})

// keysymOf returns the keysym for a character: the legacy keysym if there
// is one (and the original was legacy), else the Unicode keysym.
func keysymOf(r rune, unicodeSym bool) uint32 {
	if r >= 0x20 && r <= 0x7e || r >= 0xa0 && r <= 0xff {
		return uint32(r)
	}
	if !unicodeSym {
		if s, ok := runeKeysyms()[r]; ok {
			return s
		}
	}
	return 0x1000000 | uint32(r)
}
