package appui

import (
	"golang.org/x/text/width"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ANSI 16 色调色板，GPU 直接绘制，无 WebView。
// 仅基础色和高亮色随主题变化，扩展色与真彩色由终端输出指定。
var ansiPaletteLight = [16]style.Color{
	s.Hex("#383a42"), s.Hex("#e45649"), s.Hex("#50a14f"), s.Hex("#c18401"),
	s.Hex("#4078f2"), s.Hex("#a626a4"), s.Hex("#0184bc"), s.Hex("#fafafa"),
	s.Hex("#4f525e"), s.Hex("#e06c75"), s.Hex("#98c379"), s.Hex("#e5c07b"),
	s.Hex("#61afef"), s.Hex("#c678dd"), s.Hex("#56b6c2"), s.Hex("#ffffff"),
}

var ansiPaletteDark = [16]style.Color{
	s.Hex("#424c56"), s.Hex("#e58d8a"), s.Hex("#86c39a"), s.Hex("#dab780"),
	s.Hex("#90b6dd"), s.Hex("#b4a1d8"), s.Hex("#81c0c6"), s.Hex("#c5ced7"),
	s.Hex("#8997a6"), nightDanger, s.Hex("#a6d3b2"), s.Hex("#e7cb9b"),
	s.Hex("#a8c9e6"), s.Hex("#cbb7e3"), s.Hex("#9ed4d5"), s.Hex("#dde2e7"),
}

var ansiPalette = ansiPaletteLight

// ansiDark 由主题切换设置；sgr 按当前主题解析颜色编号。
var ansiDark bool

const maxScrollback = 10000
const terminalInset float32 = 8
const terminalCellWidth float32 = 8.4
const cursorInterval = 550 * time.Millisecond

// termCell 终端单元格。
type termCell struct {
	r     rune
	marks string
	fg    style.Color // 零值表示默认前景色
	bg    style.Color // 零值表示默认背景色
	bold  bool
	under bool
	rev   bool
}

func (c termCell) blank() bool {
	return (c.r == 0 || c.r == ' ') && !c.bg.IsSet() && !c.rev
}

// termScreen 纯 Go 实现的 ANSI/xterm 屏幕缓冲区，由 MyGo Painter 绘制到 GPU。
type termScreen struct {
	mu         sync.Mutex
	lastOutput time.Time
	cols       int
	rows       int
	lines      [][]termCell // 最后 rows 行为可视区，之前为回滚区
	curLine    int          // lines 中的绝对行号
	curCol     int
	saveLine   int
	saveCol    int
	fg         style.Color
	bg         style.Color
	bold       bool
	under      bool
	rev        bool
	showCur    bool

	normal         *termScreen
	wrapPending    bool
	pending        []byte
	anchor, extent int
	selecting      bool
	scroll         int
	state          int // 0 普通 1 ESC 2 CSI 3 OSC 4 跳过 ESC 后续 5 等待 OSC ST
	params         strings.Builder
}

func newTermScreen(cols, rows int) *termScreen {
	if cols < 20 {
		cols = 80
	}
	if rows < 5 {
		rows = 24
	}
	t := &termScreen{cols: cols, rows: rows, showCur: true}
	t.lines = make([][]termCell, rows)
	for i := range t.lines {
		t.lines[i] = make([]termCell, cols)
	}
	t.curLine = 0
	return t
}

func (t *termScreen) resize(cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.normal != nil {
		t.normal.resize(cols, rows)
	}
	if cols <= 0 || rows <= 0 || (cols == t.cols && rows == t.rows) {
		return
	}
	// 缩小窗口时优先去掉光标下方的空行，保留回滚区。
	for len(t.lines) > rows && len(t.lines) > t.curLine+1 {
		blank := true
		for _, c := range t.lines[len(t.lines)-1] {
			if !c.blank() {
				blank = false
				break
			}
		}
		if !blank {
			break
		}
		t.lines = t.lines[:len(t.lines)-1]
	}
	for i, line := range t.lines {
		if len(line) != cols {
			next := make([]termCell, cols)
			copy(next, line)
			t.lines[i] = next
		}
	}
	for len(t.lines) < rows {
		t.lines = append(t.lines, make([]termCell, cols))
	}
	t.wrapPending = false
	t.anchor, t.extent = 0, 0
	t.cols, t.rows = cols, rows
	t.curLine = max(t.curLine, len(t.lines)-rows)
	t.curCol = min(t.curCol, cols-1)
	t.scroll = min(t.scroll, len(t.lines)-rows)
}

func (t *termScreen) cell(line, col int) *termCell {
	if line < 0 || col < 0 {
		return nil
	}
	for line >= len(t.lines) {
		t.lines = append(t.lines, make([]termCell, t.cols))
	}
	if col >= t.cols {
		return nil
	}
	return &t.lines[line][col]
}

func (t *termScreen) blankLine() []termCell {
	row := make([]termCell, t.cols)
	for i := range row {
		row[i].r = ' '
	}
	return row
}

func (t *termScreen) ensureVisibleRow() {
	top := len(t.lines) - t.rows
	if t.curLine < top {
		t.curLine = top
	}
	if t.curLine >= len(t.lines) {
		for len(t.lines) <= t.curLine {
			t.lines = append(t.lines, t.blankLine())
		}
	}
}

func (t *termScreen) alternate(on bool) {
	if on == (t.normal != nil) {
		return
	}
	if on {
		t.normal = &termScreen{lines: t.lines, cols: t.cols, rows: t.rows, curLine: t.curLine, curCol: t.curCol, saveLine: t.saveLine, saveCol: t.saveCol, scroll: t.scroll, fg: t.fg, bg: t.bg, bold: t.bold, under: t.under, rev: t.rev, showCur: t.showCur, wrapPending: t.wrapPending}
		t.lines = make([][]termCell, t.rows)
		for i := range t.lines {
			t.lines[i] = t.blankLine()
		}
		t.curLine, t.curCol, t.saveLine, t.saveCol, t.scroll = 0, 0, 0, 0, 0
		t.wrapPending = false
	} else {
		n := t.normal
		t.lines, t.curLine, t.curCol, t.saveLine, t.saveCol, t.scroll = n.lines, n.curLine, n.curCol, n.saveLine, n.saveCol, n.scroll
		t.fg, t.bg, t.bold, t.under, t.rev, t.showCur, t.wrapPending = n.fg, n.bg, n.bold, n.under, n.rev, n.showCur, n.wrapPending
		t.normal = nil
	}
	t.anchor, t.extent, t.selecting = 0, 0, false
}

func (t *termScreen) newline() {
	t.wrapPending = false
	t.curCol = 0
	t.curLine++
	if t.curLine >= len(t.lines) {
		t.lines = append(t.lines, t.blankLine())
	}
	limit := t.rows + maxScrollback
	if t.normal != nil {
		limit = t.rows
	}
	if len(t.lines) > limit {
		drop := len(t.lines) - limit
		clear(t.lines[:drop])
		t.lines = t.lines[drop:]
		t.curLine -= drop
		t.anchor = max(0, t.anchor-drop*t.cols)
		t.extent = max(0, t.extent-drop*t.cols)
	}
	t.ensureVisibleRow()
}

func (t *termScreen) put(r rune) {
	if r == '\r' || r == '\b' || r == '\t' {
		t.wrapPending = false
	}
	switch r {
	case '\r':
		t.curCol = 0
		return
	case '\n':
		t.newline()
		return
	case '\b':
		if t.curCol > 0 {
			t.curCol--
		}
		return
	case '\t':
		t.curCol = min((t.curCol/8+1)*8, t.cols-1)
		return
	case 7, 0:
		return
	}
	if r < 32 && r != '\t' {
		return
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200d || r == 0x200b {
		col := t.curCol - 1
		if t.wrapPending {
			col++
		}
		if col >= 0 && t.lines[t.curLine][col].r == -1 {
			col--
		}
		if col >= 0 {
			c := &t.lines[t.curLine][col]
			if len(c.marks) < 64 {
				c.marks += string(r)
			}
		}
		return
	}
	wide := width.LookupRune(r).Kind()
	double := t.cols > 1 && (wide == width.EastAsianWide || wide == width.EastAsianFullwidth)
	if t.wrapPending || double && t.curCol == t.cols-1 {
		t.newline()
	}
	t.ensureVisibleRow()
	c := t.cell(t.curLine, t.curCol)
	if c == nil {
		t.newline()
		c = t.cell(t.curLine, t.curCol)
		if c == nil {
			return
		}
	}
	*c = termCell{r: r, fg: t.fg, bg: t.bg, bold: t.bold, under: t.under, rev: t.rev}
	t.curCol++
	if double {
		t.lines[t.curLine][t.curCol] = termCell{r: -1, bg: t.bg}
		t.curCol++
	}
	if t.curCol >= t.cols {
		t.curCol = t.cols - 1
		t.wrapPending = true
	}
}

// Feed 解析 ANSI 字节流并更新屏幕。
func (t *termScreen) Feed(data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lastOutput = time.Now()
	if len(t.pending) > 0 {
		data = append(t.pending, data...)
		t.pending = nil
	}
	for len(data) > 0 {
		if !utf8.FullRune(data) {
			t.pending = append(t.pending, data...)
			break
		}
		r, n := utf8.DecodeRune(data)
		data = data[n:]
		switch t.state {
		case 1: // ESC
			if r == '[' {
				t.state = 2
				t.params.Reset()
			} else if r == ']' {
				t.state = 3

			} else if r == '(' || r == ')' || r == '#' || r == '%' {
				t.state = 4 // 跳过下一字节
			} else {
				t.state = 0
			}
		case 2: // CSI
			if r >= 0x30 && r <= 0x3f || r == ';' || r == ':' {
				if t.params.Len() < 1024 {
					t.params.WriteRune(r)
				}
			} else if r >= 0x40 && r <= 0x7e {
				t.csi(r, t.params.String())
				t.params.Reset()
				t.state = 0
			} else {
				t.state = 0
			}
		case 3: // OSC：忽略标题等控制序列直到 BEL 或 ST
			if r == 7 {
				t.state = 0
			} else if r == 0x1b {
				t.state = 5 // 下一个字符结束 OSC（ST）
			} else {
				// 标题无需缓存。
			}
		case 4, 5:
			t.state = 0
		default:
			if r == 0x1b {
				t.state = 1
			} else {
				t.put(r)
			}
		}
	}
}

func (t *termScreen) csi(final rune, raw string) {
	p := strings.TrimLeft(raw, "?><= ")
	nums := []int{}
	for _, part := range strings.Split(p, ";") {
		n, _ := strconv.Atoi(part)
		nums = append(nums, max(0, min(n, 1<<20)))
	}
	get := func(i, def int) int {
		if i < len(nums) && nums[i] > 0 {
			return nums[i]
		}
		return def
	}
	if final != 'm' && final != 'h' && final != 'l' {
		t.wrapPending = false
	}
	switch final {
	case 'E', 'F':
		dir := 1
		if final == 'F' {
			dir = -1
		}
		t.curLine = min(len(t.lines)-1, max(len(t.lines)-t.rows, t.curLine+dir*get(0, 1)))
		t.curCol = 0
	case 'd':
		t.curLine = len(t.lines) - t.rows + min(t.rows, get(0, 1)) - 1
	case 'P', '@', 'X':
		row := t.lines[t.curLine][t.curCol:]
		n := min(len(row), get(0, 1))
		if final == 'P' {
			copy(row, row[n:])
			row = row[len(row)-n:]
		}
		if final == '@' {
			copy(row[n:], row)
		}
		for i := 0; i < n; i++ {
			row[i] = termCell{r: ' ', bg: t.bg}
		}
	case 'm':
		t.sgr(nums)
	case 'H', 'f':
		row, col := get(0, 1), get(1, 1)
		top := len(t.lines) - t.rows
		t.curLine = min(max(top+row-1, top), len(t.lines)-1)
		t.curCol = min(max(col-1, 0), t.cols-1)
	case 'A':
		top := len(t.lines) - t.rows
		t.curLine = max(t.curLine-get(0, 1), top)
	case 'B':
		t.curLine = min(t.curLine+get(0, 1), len(t.lines)-1)
	case 'C':
		t.curCol = min(t.curCol+get(0, 1), t.cols-1)
	case 'D':
		t.curCol = max(t.curCol-get(0, 1), 0)
	case 'G':
		t.curCol = min(get(0, 1)-1, t.cols-1)
	case 'J':
		switch get(0, 0) {
		case 2, 3:
			t.lines = make([][]termCell, t.rows)
			for i := range t.lines {
				t.lines[i] = t.blankLine()
			}
			t.curLine, t.curCol, t.scroll = 0, 0, 0
		case 0:
			for x := t.curCol; x < t.cols; x++ {
				if c := t.cell(t.curLine, x); c != nil {
					*c = termCell{r: ' '}
				}
			}
			for y := t.curLine + 1; y < len(t.lines); y++ {
				t.lines[y] = t.blankLine()
			}
		case 1:
			top := len(t.lines) - t.rows
			for y := top; y < t.curLine; y++ {
				t.lines[y] = t.blankLine()
			}
			for x := 0; x <= t.curCol; x++ {
				if c := t.cell(t.curLine, x); c != nil {
					*c = termCell{r: ' '}
				}
			}
		}
	case 'K':
		switch get(0, 0) {
		case 1:
			for x := 0; x <= t.curCol; x++ {
				if c := t.cell(t.curLine, x); c != nil {
					*c = termCell{r: ' '}
				}
			}
		case 2:
			t.lines[t.curLine] = t.blankLine()
		default:
			for x := t.curCol; x < t.cols; x++ {
				if c := t.cell(t.curLine, x); c != nil {
					*c = termCell{r: ' '}
				}
			}
		}
	case 's':
		t.saveLine, t.saveCol = t.curLine, t.curCol
	case 'u':
		t.curLine, t.curCol = min(t.saveLine, len(t.lines)-1), min(t.saveCol, t.cols-1)
		t.ensureVisibleRow()
	case 'h', 'l':
		if strings.HasPrefix(raw, "?") {
			for _, mode := range nums {
				switch mode {
				case 25:
					t.showCur = final == 'h'
				case 47, 1047, 1049:
					t.alternate(final == 'h')
				}
			}
		}
	}
}

func (t *termScreen) sgr(nums []int) {
	palette := ansiPaletteLight
	if ansiDark {
		palette = ansiPaletteDark
	}
	if len(nums) == 0 {
		nums = []int{0}
	}
	for i := 0; i < len(nums); i++ {
		n := nums[i]
		switch {
		case n == 0:
			t.fg, t.bg, t.bold, t.under, t.rev = style.Color{}, style.Color{}, false, false, false
		case n == 1:
			t.bold = true
		case n == 4:
			t.under = true
		case n == 7:
			t.rev = true
		case n == 22:
			t.bold = false
		case n == 24:
			t.under = false
		case n == 27:
			t.rev = false
		case n == 39:
			t.fg = style.Color{}
		case n == 49:
			t.bg = style.Color{}
		case n >= 30 && n <= 37:
			t.fg = palette[n-30]
		case n >= 90 && n <= 97:
			t.fg = palette[n-90+8]
		case n >= 40 && n <= 47:
			t.bg = palette[n-40]
		case n >= 100 && n <= 107:
			t.bg = palette[n-100+8]
		case n == 38 || n == 48:
			if i+1 >= len(nums) {
				continue
			}
			target := &t.fg
			if n == 48 {
				target = &t.bg
			}
			switch nums[i+1] {
			case 5:
				if i+2 < len(nums) {
					*target = ansi256With(nums[i+2], palette)
					i += 2
				}
			case 2:
				if i+4 < len(nums) {
					*target = style.RGB(uint8(nums[i+2]), uint8(nums[i+3]), uint8(nums[i+4]))
					i += 4
				}
			default:
				i++
			}
		}
	}
}

func ansi256With(n int, palette [16]style.Color) style.Color {
	if n >= 0 && n < 16 {
		return palette[n]
	}
	if n >= 16 && n < 232 {
		v := n - 16
		level := [6]uint8{0, 95, 135, 175, 215, 255}
		return style.RGB(level[v/36], level[(v/6)%6], level[v%6])
	}
	g := uint8(8 + (n-232)*10)
	return style.RGB(g, g, g)
}

// paint 在 GPU 上绘制终端屏幕与光标。
func (t *termScreen) paint(p *ui.Painter, r ui.Rect, dark bool, focused bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	defaultFG := style.Hex("#334155")
	defaultBG := style.Hex("#f4f6f9")
	cursorCol := s.Hex("#16a34a")
	selection := style.RGBA(60, 145, 245, 0.3)
	if dark {
		defaultFG = ansiPaletteDark[7]
		defaultBG = nightTerminal
		cursorCol = nightAccent
		selection = style.RGBA(117, 163, 202, 0.30)
	}
	p.Fill(r, defaultBG, 0)

	cols := max(t.cols, 1)
	cellW := terminalCellWidth
	lineH := cellHForFont()
	rows := max(1, int(r.H/lineH))
	if rows > len(t.lines) {
		rows = len(t.lines)
	}
	start := max(0, len(t.lines)-rows-t.scroll)
	font := ui.Font{Family: "Cascadia Code, JetBrains Mono, Consolas, monospace", Size: 14, Features: "liga=0, calt=0"}
	fontBold := font
	fontBold.Weight = 700
	metrics := font.Metrics()
	baseline := metrics.Ascent + (lineH-metrics.Ascent-metrics.Descent)/2

	for ry := 0; ry < rows; ry++ {
		line := t.lines[start+ry]
		y := r.Y + float32(ry)*lineH
		// 背景色块
		bgRun := -1
		bgColor := style.Color{}
		for x := 0; x <= cols; x++ {
			var c termCell
			if x < cols {
				c = line[x]
			}
			bg := c.bg
			if c.rev {
				bg = c.fg
				if !bg.IsSet() {
					bg = defaultFG
				}
			} else if !bg.IsSet() {
				bg = style.Color{}
			}
			if bgRun >= 0 && (x == cols || bg != bgColor) {
				p.Fill(ui.Rect{X: r.X + float32(bgRun)*cellW, Y: y, W: float32(x-bgRun)*cellW + 0.5, H: lineH}, bgColor, 0)
				bgRun = -1
			}
			if x < cols && bg.IsSet() && bgRun < 0 {
				bgRun, bgColor = x, bg
			}
		}
		if t.anchor != t.extent {
			base := (start + ry) * cols
			left := max(0, min(t.anchor, t.extent)-base)
			right := min(cols, max(t.anchor, t.extent)-base)
			if right > left {
				p.Fill(ui.Rect{X: r.X + float32(left)*cellW, Y: y, W: float32(right-left) * cellW, H: lineH}, selection, 0)
			}
		}
		// 文本按前景色与字重分段绘制，减少 Shape 次数
		runStart := 0
		curFG := style.Color{}
		curBold := false
		flush := func(end int) {
			if end <= runStart {
				return
			}
			var sb strings.Builder
			columns := make([]int, 0, end-runStart)
			for x := runStart; x < end; x++ {
				ch := line[x].r
				if ch == -1 {
					continue
				}
				if ch == 0 || ch < 32 {
					ch = ' '
				}
				sb.WriteRune(ch)
				columns = append(columns, x-runStart)
				for _, mark := range line[x].marks {
					sb.WriteRune(mark)
					columns = append(columns, x-runStart)
				}
			}
			text := strings.TrimRight(sb.String(), " ")
			if text == "" {
				return
			}
			f := font
			if curBold {
				f = fontBold
			}
			fg := curFG
			if !fg.IsSet() {
				fg = defaultFG
			}
			glyphs := ui.Shape(text, f)
			alignTerminalGlyphs(glyphs, columns)
			p.Glyphs(glyphs, r.X+float32(runStart)*cellW, y+baseline, fg)
			if line[runStart].under {
				p.Line(r.X+float32(runStart)*cellW, y+lineH-1,
					r.X+float32(end)*cellW, y+lineH-1, 1, fg)
			}
		}
		for x := 0; x <= cols; x++ {
			var c termCell
			if x < cols {
				c = line[x]
			}
			fg := c.fg
			if c.rev {
				fg = c.bg
				if !fg.IsSet() {
					fg = defaultBG
				}
			}
			if x < cols && (fg != curFG || c.bold != curBold || c.under != line[runStart].under) {
				flush(x)
				runStart, curFG, curBold = x, fg, c.bold
			}
		}
		flush(cols)
	}
	// 光标
	if focused && t.showCur {
		cy := t.curLine - start
		if cy >= 0 && cy < rows {
			elapsed := time.Since(t.lastOutput)
			if t.lastOutput.IsZero() {
				t.lastOutput = time.Now()
				elapsed = 0
			}
			p.RepaintAfter(cursorInterval - elapsed%cursorInterval)
			if elapsed/cursorInterval%2 == 0 {
				cx := t.curCol
				if t.wrapPending {
					cx++
				}
				p.Fill(ui.Rect{X: r.X + min(float32(cx)*cellW, r.W-2), Y: r.Y + float32(cy)*lineH, W: 2, H: lineH - 1}, cursorCol, 0)
			}
		}
	}
}

// Shape 按字体度量排版，终端按列定位。保留同一字簇内附加符号的相对偏移。
func alignTerminalGlyphs(glyphs []ui.Glyph, columns []int) {
	last := -1
	var offset float32
	for i, g := range glyphs {
		if g.Cluster < 0 || g.Cluster >= len(columns) {
			continue
		}
		if g.Cluster != last {
			last = g.Cluster
			offset = float32(columns[last])*terminalCellWidth - g.X
		}
		glyphs[i].X += offset
	}
}
func (t *termScreen) scrollBy(delta int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.scroll = max(0, min(len(t.lines)-t.rows, t.scroll+delta))
}
func cellHForFont() float32 { return 18 }

func (t *termScreen) selectAt(e ui.PointerEvent, bounds ui.Rect) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if bounds.W <= 0 {
		return
	}
	if e.Kind == ui.PointerPress {
		t.selecting = true
	}
	if !t.selecting {
		return
	}
	row := max(0, min(t.rows-1, int((e.Y-terminalInset)/cellHForFont())))
	col := max(0, min(t.cols, int((e.X-terminalInset)/terminalCellWidth+0.5)))
	pos := (len(t.lines)-t.rows-t.scroll+row)*t.cols + col
	if e.Kind == ui.PointerPress {
		t.anchor = pos
	}
	t.extent = pos
	if e.Kind == ui.PointerRelease || e.Kind == ui.PointerCancel {
		t.selecting = false
	}
}

func (t *termScreen) takeSelection() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lo, hi := min(t.anchor, t.extent), max(t.anchor, t.extent)
	t.anchor, t.extent = 0, 0
	var lines []string
	for lo < hi {
		row := lo / t.cols
		end := min(hi, (row+1)*t.cols)
		var text strings.Builder
		for _, c := range t.lines[row][lo%t.cols : end-row*t.cols] {
			if c.r < 0 {
				continue
			}
			if c.r == 0 {
				text.WriteByte(' ')
			} else {
				text.WriteRune(c.r)
				text.WriteString(c.marks)
			}
		}
		lines = append(lines, strings.TrimRight(text.String(), " "))
		lo = end
	}
	return strings.Join(lines, "\n")
}
