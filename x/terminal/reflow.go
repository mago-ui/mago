package terminal

// reflow wraps the scrollback and the main screen again for cols
// columns, rows rows: the lines that wrapped are joined and cut anew.
// The cursor of the main screen stays on its character and on its row
// of the screen if it can; lines that no longer fit above it go to the
// scrollback. Resize then fits the screens to rows.
func (t *Terminal) reflow(cols, rows int) {
	// The main screen's cursor: the saved one while the alternate
	// screen is shown.
	cx, cy, wrapPending := t.x, t.y, t.pendingWrap
	if t.altActive {
		cx, cy, wrapPending = t.saved[0].x, t.saved[0].y, t.saved[0].pendingWrap
	}
	oldHist := len(t.history)
	cy += oldHist
	lines := make([]Line, 0, oldHist+len(t.main))
	lines = append(append(lines, t.history...), t.main...)
	// The blank lines below the cursor are not kept.
	end := len(lines)
	for end > cy+1 && isBlankLine(lines[end-1]) {
		end--
	}
	lines = lines[:end]

	var out []Line
	newY, newX := -1, 0
	for i := 0; i < len(lines); {
		j := i
		for j < len(lines)-1 && lines[j].Wrapped {
			j++
		}
		// A line that did not wrap and fits stays as it is: the lines
		// of the scrollback may be shorter than the width, and the ones
		// on the screen are padded below.
		if l := lines[i]; i == j && cy != i && (len(l.Cells) <= cols || usedCells(l) <= cols) {
			if len(l.Cells) > cols {
				l.Cells = l.Cells[:cols]
			}
			out = append(out, l)
			i++
			continue
		}
		n := 0
		for y := i; y <= j; y++ {
			n += len(lines[y].Cells)
		}
		cells := make([]Cell, 0, n+1)
		at := -1 // the cursor's cell in cells
		for y := i; y <= j; y++ {
			c := lines[y].Cells
			if y < j {
				// A wide character that did not fit left a blank at
				// the end of the line it wrapped from.
				if n := len(c); n > 0 && c[n-1] == (Cell{Width: 1, Bg: c[n-1].Bg}) &&
					len(lines[y+1].Cells) > 0 && lines[y+1].Cells[0].Width == 2 {
					c = c[:n-1]
				}
			} else {
				c = c[:usedCells(lines[y])]
			}
			if y == cy {
				at = len(cells) + cx
			}
			cells = append(cells, c...)
		}
		if at >= 0 {
			for len(cells) <= at {
				cells = append(cells, Cell{Width: 1})
			}
		}
		row := make([]Cell, 0, cols)
		flush := func(wrapped bool) {
			if wrapped {
				row = fitLine(Line{Cells: row}, cols).Cells
			}
			out = append(out, Line{Cells: row, Wrapped: wrapped})
			row = make([]Cell, 0, cols)
		}
		for k := 0; k < len(cells); k++ {
			c := cells[k]
			w := max(int(c.Width), 1)
			if c.Width == 2 && cols < 2 {
				c, w = Cell{Width: 1, Bg: c.Bg}, 1 // no room for it
			}
			if len(row)+w > cols {
				flush(true)
			}
			if k == at {
				newY, newX = len(out), len(row)
			}
			row = append(row, c)
			if c.Width == 2 {
				if k+1 < len(cells) && cells[k+1].Width == 0 {
					k++
					row = append(row, cells[k])
				} else {
					row = append(row, Cell{Link: c.Link, Fg: c.Fg, Bg: c.Bg, Attr: c.Attr})
				}
			}
		}
		flush(false)
		i = j + 1
	}
	if newY < 0 { // not reached: the cursor's line is always cut anew
		newY, newX = len(out)-1, 0
	}
	newWrap := false
	if wrapPending {
		newX++
		if newX >= cols {
			newX, newWrap = cols-1, true
		}
	}
	// The cursor keeps its row on the screen if it can.
	row := min(cy-oldHist, rows-1)
	top := min(max(newY-row, 0), len(out))
	if len(out)-top > rows && newY-top >= rows {
		top = newY - rows + 1
	}
	hist := out[:top:top]
	screen := out[top:]
	for i := range screen {
		screen[i] = fitLine(screen[i], cols)
	}
	// The first line kept keeps its number, as Snapshot.Scrolled has it.
	first := t.scrolled - oldHist
	if over := len(hist) - t.maxHistory(); over > 0 {
		hist = hist[over:]
		first += over
	}
	t.scrolled = first + len(hist)
	t.history = hist
	for len(screen) < len(t.main) {
		screen = append(screen, newLine(cols, Cell{}))
	}
	t.main = screen
	newY -= top
	if t.altActive {
		t.saved[0].x, t.saved[0].y, t.saved[0].pendingWrap = newX, newY, newWrap
	} else {
		t.x, t.y, t.pendingWrap = newX, newY, newWrap
	}
}

// usedCells returns how many cells of l come before its trailing
// blanks.
func usedCells(l Line) int {
	n := len(l.Cells)
	for n > 0 {
		c := &l.Cells[n-1]
		if c.R != 0 || c.Width != 1 || c.Bg != 0 || c.Fg != 0 || c.Attr != 0 || c.Link != 0 || c.Comb[0] != 0 {
			break
		}
		n--
	}
	return n
}

func isBlankLine(l Line) bool { return !l.Wrapped && usedCells(l) == 0 }
