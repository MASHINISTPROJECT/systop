package main

import (
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// sortField is the column the process table is ordered by.
type sortField int

const (
	sortCPU sortField = iota
	sortMem
	sortPID
	sortName
)

func (s sortField) String() string {
	switch s {
	case sortMem:
		return "mem"
	case sortPID:
		return "pid"
	case sortName:
		return "name"
	default:
		return "cpu"
	}
}

// killSignals are offered in the kill dialog.
var killSignals = []struct {
	name string
	sig  syscall.Signal
}{
	{"SIGTERM", syscall.SIGTERM},
	{"SIGKILL", syscall.SIGKILL},
	{"SIGINT", syscall.SIGINT},
	{"SIGHUP", syscall.SIGHUP},
	{"SIGSTOP", syscall.SIGSTOP},
	{"SIGCONT", syscall.SIGCONT},
}

// histogramLimit bounds the history slices.
const histogramLimit = 2000

// App is the whole interactive UI state.
type App struct {
	sampler  *Sampler
	snap     *Snapshot
	interval time.Duration
	noColor  bool

	cpuHist  []float64
	coreHist [][]float64
	memHist  []float64
	netHist  []float64
	diskHist []float64

	paused bool
	help   bool

	filter       string
	filterActive bool

	killOpen bool
	killSig  int

	sortBy   sortField
	sortDesc bool

	sel    int
	offset int

	width, height int
	status        string
	statusUntil   time.Time
}

// NewApp prepares the UI with sane defaults.
func NewApp(interval time.Duration, noColor bool) *App {
	return &App{
		sampler:  NewSampler(),
		interval: interval,
		noColor:  noColor,
		sortBy:   sortCPU,
		sortDesc: true,
		width:    80,
		height:   24,
	}
}

// runTUI is the main interactive loop.
func (a *App) Run() error {
	raw, err := makeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return fmt.Errorf("cannot set raw terminal mode: %w", err)
	}
	out := os.Stdout
	if w, h, err := termSize(int(out.Fd())); err == nil {
		a.width, a.height = w, h
	}
	fmt.Fprint(out, escAltOn+escHideCu)
	defer func() {
		fmt.Fprint(out, escShowCu+escAltOff)
		raw.restore()
	}()

	keys := make(chan Key, 16)
	go readKeys(os.Stdin, keys)

	winch := make(chan os.Signal, 4)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)

	quit := make(chan os.Signal, 4)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	// Prime the counters so the first frame already has rates.
	_, _ = a.sampler.Sample()
	time.Sleep(120 * time.Millisecond)
	a.collect()

	ticker := time.NewTicker(a.interval)
	defer ticker.Stop()

	a.render(out)
	for {
		select {
		case <-quit:
			return nil
		case <-winch:
			if w, h, err := termSize(int(out.Fd())); err == nil {
				a.width, a.height = w, h
				fmt.Fprint(out, escClrAll)
			}
			a.render(out)
		case k := <-keys:
			before := a.interval
			if a.handleKey(k) {
				return nil
			}
			if a.interval != before {
				ticker.Reset(a.interval)
			}
			a.render(out)
		case <-ticker.C:
			if !a.paused {
				a.collect()
			}
			a.render(out)
		}
	}
}

// collect samples the system and appends to the histories.
func (a *App) collect() {
	snap, err := a.sampler.Sample()
	if err != nil {
		return
	}
	a.snap = snap
	a.cpuHist = appendCapped(a.cpuHist, snap.CPU.Total)
	for len(a.coreHist) < len(snap.CPU.PerCore) {
		a.coreHist = append(a.coreHist, nil)
	}
	for i, v := range snap.CPU.PerCore {
		a.coreHist[i] = appendCapped(a.coreHist[i], v)
	}
	a.memHist = appendCapped(a.memHist, snap.Mem.UsedPct())
	a.netHist = appendCapped(a.netHist, snap.Net.Rx+snap.Net.Tx)
	a.diskHist = appendCapped(a.diskHist, snap.Disk.Read+snap.Disk.Write)
}

func appendCapped(s []float64, v float64) []float64 {
	if v < 0 || v != v { // skip negatives and NaN
		v = 0
	}
	s = append(s, v)
	if len(s) > histogramLimit {
		s = s[len(s)-histogramLimit:]
	}
	return s
}

// handleKey processes one key press; it returns true to quit.
func (a *App) handleKey(k Key) bool {
	// Kill dialog first: it captures navigation and Enter.
	if a.killOpen {
		switch k.Code {
		case keyEsc:
			a.killOpen = false
		case keyUp:
			a.killSig = (a.killSig + len(killSignals) - 1) % len(killSignals)
		case keyDown, keyTab:
			a.killSig = (a.killSig + 1) % len(killSignals)
		case keyEnter:
			a.doKill()
			a.killOpen = false
		}
		return false
	}
	// Help overlay: any key closes it.
	if a.help {
		if k.Code != keyNone {
			a.help = false
		}
		return false
	}
	// Filter input mode.
	if a.filterActive {
		switch k.Code {
		case keyEsc:
			a.filter = ""
			a.filterActive = false
		case keyEnter:
			a.filterActive = false
		case keyBackspace:
			if len(a.filter) > 0 {
				a.filter = a.filter[:len(a.filter)-1]
			}
		case keyChar:
			a.filter += string(k.Rune)
			a.sel = 0
			a.offset = 0
		}
		return false
	}

	switch k.Code {
	case keyCtrlC:
		return true
	case keyEsc:
		if a.filter != "" {
			a.filter = ""
			a.sel = 0
		}
	case keyUp:
		a.moveSel(-1)
	case keyDown:
		a.moveSel(1)
	case keyPgUp:
		a.moveSel(-10)
	case keyPgDn:
		a.moveSel(10)
	case keyHome:
		a.sel = 0
	case keyEnd:
		a.sel = len(a.visibleProcs()) - 1
	case keyChar:
		switch k.Rune {
		case 'q', 'Q':
			return true
		case 'h', '?', 'H':
			a.help = true
		case 'p', 'P':
			a.paused = !a.paused
			a.setStatus(map[bool]string{true: "paused", false: "resumed"}[a.paused])
		case 's':
			a.sortBy = (a.sortBy + 1) % 4
			a.sel = 0
			a.offset = 0
			a.setStatus("sort: " + a.sortBy.String())
		case 'r', 'R':
			a.sortDesc = !a.sortDesc
		case 'j':
			a.moveSel(1)
		case 'k':
			a.moveSel(-1)
		case '/', 'f', 'F':
			a.filterActive = true
		case 'x', 'X':
			if len(a.visibleProcs()) > 0 {
				a.killOpen = true
				a.killSig = 0
			}
		case '[':
			a.setInterval(-1)
		case ']':
			a.setInterval(1)
		}
	}
	return false
}

// intervalSteps are the refresh rates the [ and ] keys walk through.
var intervalSteps = []time.Duration{
	100 * time.Millisecond,
	250 * time.Millisecond,
	500 * time.Millisecond,
	time.Second,
	2 * time.Second,
	5 * time.Second,
}

// nextStep walks to the neighbouring refresh rate: dir=+1 slower, dir=-1
// faster. Values that are not in the list snap to the closest step.
func nextStep(cur time.Duration, dir int) time.Duration {
	if dir > 0 {
		for _, step := range intervalSteps {
			if step > cur {
				return step
			}
		}
		return intervalSteps[len(intervalSteps)-1]
	}
	for i := len(intervalSteps) - 1; i >= 0; i-- {
		if intervalSteps[i] < cur {
			return intervalSteps[i]
		}
	}
	return intervalSteps[0]
}

func (a *App) setInterval(dir int) {
	a.interval = nextStep(a.interval, dir)
	a.setStatus(fmt.Sprintf("interval: %s", a.interval))
}

func (a *App) setStatus(s string) {
	a.status = s
	a.statusUntil = time.Now().Add(2 * time.Second)
}

func (a *App) moveSel(delta int) {
	list := a.visibleProcs()
	if len(list) == 0 {
		a.sel = 0
		return
	}
	a.sel += delta
	if a.sel < 0 {
		a.sel = 0
	}
	if a.sel >= len(list) {
		a.sel = len(list) - 1
	}
}

func (a *App) doKill() {
	list := a.visibleProcs()
	if a.sel >= len(list) {
		return
	}
	p := list[a.sel]
	sig := killSignals[a.killSig]
	if err := syscall.Kill(p.PID, sig.sig); err != nil {
		a.setStatus(fmt.Sprintf("%s %d: %v", sig.name, p.PID, err))
		return
	}
	a.setStatus(fmt.Sprintf("%s → pid %d (%s)", sig.name, p.PID, truncate(p.Command, 24)))
}

// visibleProcs returns the process list after filtering and sorting.
func (a *App) visibleProcs() []Proc {
	if a.snap == nil {
		return nil
	}
	list := make([]Proc, 0, len(a.snap.Procs))
	needle := strings.ToLower(a.filter)
	for _, p := range a.snap.Procs {
		if needle != "" {
			hay := strings.ToLower(p.Command) + " " + strings.ToLower(p.User) + " " + strconv.Itoa(p.PID)
			if !strings.Contains(hay, needle) {
				continue
			}
		}
		list = append(list, p)
	}
	sort.SliceStable(list, func(i, j int) bool {
		var less bool
		switch a.sortBy {
		case sortMem:
			less = list[i].RSS < list[j].RSS
		case sortPID:
			less = list[i].PID < list[j].PID
		case sortName:
			less = strings.ToLower(list[i].Command) < strings.ToLower(list[j].Command)
		default:
			if list[i].CPU != list[j].CPU {
				less = list[i].CPU < list[j].CPU
			} else {
				less = list[i].RSS < list[j].RSS
			}
		}
		if a.sortDesc {
			return !less && !equalProc(list[i], list[j], a.sortBy)
		}
		return less
	})
	return list
}

func equalProc(a, b Proc, f sortField) bool {
	switch f {
	case sortMem:
		return a.RSS == b.RSS
	case sortPID:
		return a.PID == b.PID
	case sortName:
		return strings.ToLower(a.Command) == strings.ToLower(b.Command)
	default:
		return a.CPU == b.CPU && a.RSS == b.RSS
	}
}

// render draws and flushes one frame.
func (a *App) render(out *os.File) {
	c := a.buildCanvas()
	var b strings.Builder
	b.WriteString(escHome)
	b.WriteString(c.Render(a.noColor))
	b.WriteString("\x1b[J")
	fmt.Fprint(out, b.String())
}

// buildCanvas composes one frame without touching the terminal; this is what
// --dump and the tests use.
func (a *App) buildCanvas() *Canvas {
	w, h := a.width, a.height
	if w < 20 {
		w = 20
	}
	if h < 6 {
		h = 6
	}
	c := NewCanvas(w, h)
	lay := ComputeLayout(w, h)

	a.drawHeader(c, lay.Header)
	a.drawCPU(c, lay.CPU)
	a.drawMem(c, lay.Mem)
	if lay.ShowNet {
		a.drawNet(c, lay.Net)
	}
	if lay.ShowDisk {
		a.drawDisk(c, lay.Disk)
	}
	a.drawProcs(c, lay.Proc)
	a.drawFooter(c, lay.Footer)

	if a.help {
		a.drawHelp(c)
	}
	if a.killOpen {
		a.drawKillDialog(c)
	}
	return c
}

// box draws a frame and calls body with the inner rectangle.
func (a *App) box(c *Canvas, r Rect, title string, focused bool, body func(c *Canvas, x, y, w, h int)) {
	if r.Empty() {
		return
	}
	c.Box(r.X, r.Y, r.W, r.H, title, colGray, focused)
	if r.H > 2 && r.W > 2 {
		body(c, r.X+1, r.Y+1, r.W-2, r.H-2)
	}
}

func (a *App) drawHeader(c *Canvas, r Rect) {
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("LOGNAME")
	}
	host := hostname()
	left := " systop "
	who := host
	if user != "" {
		who = user + "@" + host
	}
	rest := ""
	if a.snap != nil {
		rest = fmt.Sprintf(" │ up %s │ load %.2f %.2f %.2f │ %d procs, %d running │ %s",
			formatUptime(a.snap.Uptime), a.snap.Load[0], a.snap.Load[1], a.snap.Load[2],
			a.snap.ProcsN, a.snap.Running, a.snap.Time.Format("15:04:05"))
	}
	c.TextBg(r.X, r.Y, padRight(left, r.W), colWhite, colBlue, true)
	c.TextBg(r.X+len([]rune(left)), r.Y, truncate(" "+who+" "+rest, r.W-len([]rune(left))), colWhite, colBlue, false)
}

func (a *App) drawFooter(c *Canvas, r Rect) {
	var text string
	switch {
	case a.filterActive:
		text = " filter: " + a.filter + "_   (Enter — применить, Esc — сбросить)"
	case a.status != "" && time.Now().Before(a.statusUntil):
		text = " " + a.status
	case a.filter != "":
		text = fmt.Sprintf(" filter=%q  sort=%s  %s", a.filter, a.sortBy, "q quit · h help · / filter · x kill")
	default:
		text = fmt.Sprintf(" %s sort · q quit · h help · / filter · x kill · p pause · [ ] interval", a.sortBy)
	}
	if a.paused {
		text = " [PAUSED]" + text
	}
	c.TextBg(r.X, r.Y, padRight(text, r.W), colWhite, colDarkGray, false)
}

// coreGrid decides how the per-core meters are laid out inside a box of the
// given inner size: columns, meters per column, and rows left for the graph.
// The history graph keeps at least two rows, and it grows into every row the
// meters do not need — so a box with few cores gets a tall btop-like graph
// instead of empty space. When the meters cannot fit side by side, up to eight
// columns are used; whatever still does not fit is announced in the title.
func coreGrid(w, h, n int) (cols, perCol, graphH int) {
	usable := h - 1 // rows under the "total" line
	if usable < 1 || n <= 0 {
		return 0, 0, 0
	}
	maxCols := (w + 1) / 16
	if maxCols < 1 {
		maxCols = 1
	}
	if maxCols > 8 {
		maxCols = 8
	}
	split := func(budget int) (int, int) {
		c := (n + budget - 1) / budget
		if c > maxCols {
			c = maxCols
		}
		if c < 1 {
			c = 1
		}
		per := (n + c - 1) / c
		if per > budget {
			per = budget
		}
		return c, per
	}

	// Very flat boxes have no room for the graph: the meters get every row.
	if usable < 4 {
		c, per := split(usable)
		return c, per, 0
	}

	// Two rows are always reserved for the history graph, the rest is shared
	// by the meters; the unused rows then go back to the graph.
	budget := usable - 2
	cols, perCol = split(budget)
	return cols, perCol, usable - perCol
}

func (a *App) drawCPU(c *Canvas, r Rect) {
	title := "cpu"
	if a.snap != nil && len(a.snap.CPU.PerCore) > 0 {
		n := len(a.snap.CPU.PerCore)
		title = fmt.Sprintf("cpu · %d cores", n)
		if r.W > 2 && r.H > 2 {
			cols, perCol, _ := coreGrid(r.W-2, r.H-2, n)
			if shown := cols * perCol; shown < n {
				title = fmt.Sprintf("cpu · %d cores (%d shown)", n, shown)
			}
		}
	}
	// The CPU name from /proc/cpuinfo goes after the core count, so a narrow
	// box truncates the model, never the number of cores.
	if a.snap != nil && a.snap.CPU.Model != "" {
		title += " · " + trimModelTail(a.snap.CPU.Model)
	}
	a.box(c, r, title, false, func(c *Canvas, x, y, w, h int) {
		if a.snap == nil || h < 1 || w < 6 {
			return
		}
		cpu := a.snap.CPU
		label := fmt.Sprintf("total %s", formatPct(cpu.Total))
		extra := ""
		if f := formatMHz(cpu.FreqMHz); f != "" {
			extra += " · " + f
		}
		if cpu.TempC > 0 {
			extra += " · " + fmt.Sprintf("%.0f°C", cpu.TempC)
		}
		barX := x + len([]rune(label)) + 2
		barW := x + w - barX
		if extra != "" {
			barW -= len([]rune(extra)) + 1
		}
		if barW < 6 {
			barW = 6
		}
		c.Text(x, y, label, colWhite, true)
		c.HBar(barX, y, barW, cpu.Total/100, usageColor(cpu.Total), colDarkGray)
		if extra != "" {
			c.Text(x+w-len([]rune(extra)), y, extra, colGray, false)
		}

		cores := cpu.PerCore
		if len(cores) == 0 {
			a.drawCPUHistory(c, x, y+1, w, h-1)
			return
		}

		// Graph on top, per-core meters below it (btop style). Cores that do
		// not fit are announced in the box title, never by overwriting a meter.
		cols, perCol, graphH := coreGrid(w, h, len(cores))
		a.drawCPUHistory(c, x, y+1, w, graphH)
		if cols == 0 {
			return
		}
		coreTop := y + 1 + graphH
		cellW := (w - (cols - 1)) / cols
		for i := 0; i < len(cores) && i < perCol*cols; i++ {
			cx := x + (i/perCol)*(cellW+1)
			a.drawCore(c, cx, coreTop+i%perCol, cellW, i, cores[i])
		}
	})
}

// drawCPUHistory draws the load history the way btop does: a gradient-filled
// area chart (cyan at the bottom, red at the top) with 100/50/0 axis labels on
// the right, newest sample at the right edge.
func (a *App) drawCPUHistory(c *Canvas, x, y, w, h int) {
	if h <= 0 || w <= 0 {
		return
	}
	gw := w
	labelW := 0
	if h >= 3 && w >= 44 {
		labelW = 6
		gw = w - labelW
	}
	c.GraphFn(x, y, gw, h, a.cpuHist, 100, func(frac float64) Color {
		return usageColor(frac * 100)
	})
	if labelW == 0 {
		return
	}
	c.Text(x+gw, y, padLeft("100%", 5), colDarkGray, false)
	if mid := y + h/2; mid > y && mid < y+h-1 {
		c.Text(x+gw, mid, padLeft("50%", 5), colDarkGray, false)
	}
	c.Text(x+gw, y+h-1, padLeft("0%", 5), colDarkGray, false)
}

// drawCore renders one core meter: "c0 ███████░░░░ 42.1% ▂▃▅▆▅▃".
func (a *App) drawCore(c *Canvas, x, y, w, idx int, pct float64) {
	label := fmt.Sprintf("c%d", idx)
	labelW := len([]rune(label))
	pctW := 6
	sparkW := 0
	switch {
	case w >= 52:
		sparkW = 16
	case w >= 40:
		sparkW = 8
	}
	avail := w - labelW - 1 - pctW
	if sparkW > 0 {
		avail -= sparkW + 1
	}
	if avail < 4 {
		sparkW = 0
		avail = w - labelW - 1 - pctW
	}
	if avail < 3 {
		// Too narrow for a bar: label and percentage only.
		c.Text(x, y, truncate(fmt.Sprintf("%s %s", label, formatPct(pct)), w), usageColor(pct), false)
		return
	}
	barX := x + labelW + 1
	c.Text(x, y, label, colGray, false)
	c.HBar(barX, y, avail, pct/100, usageColor(pct), colDarkGray)
	sparkX := x + w - sparkW
	pctX := sparkX - pctW
	c.Text(pctX, y, padLeft(formatPct(pct), pctW-1), usageColor(pct), false)
	if sparkW > 0 && idx < len(a.coreHist) {
		c.Spark(sparkX, y, sparkW, a.coreHist[idx], 100, colGreen, func(v float64) Color {
			return usageColor(v)
		})
	}
}

func (a *App) drawMem(c *Canvas, r Rect) {
	a.box(c, r, "mem", false, func(c *Canvas, x, y, w, h int) {
		if a.snap == nil || h < 1 || w < 10 {
			return
		}
		m := a.snap.Mem
		usedLine := fmt.Sprintf("%s / %s (%s)", formatBytes(float64(m.Used())), formatBytes(float64(m.Total)), formatPct(m.UsedPct()))
		c.Text(x, y, padRight(usedLine, w), colWhite, true)
		if h >= 2 {
			barX := x + len([]rune(usedLine)) + 1
			barW := x + w - barX
			if barW < 6 {
				barW = 6
			}
			c.HBar(barX, y, barW, m.UsedPct()/100, colMagenta, colDarkGray)
		}

		// Free/available comes first (it is what the box is about), then swap
		// and buffers/cached. The graph takes whatever rows are left over.
		rows := h - 1
		faRows := 1
		if w < 44 {
			faRows = 2 // label and value do not fit side by side
		}
		need := faRows
		swapRow := m.SwapTotal > 0 && rows >= need+2
		if swapRow {
			need++
		}
		infoRow := rows >= need+2
		if infoRow {
			need++
		}
		graphH := rows - need
		if graphH > 0 {
			c.Graph(x, y+1, w, graphH, a.memHist, 100, colMagenta)
		}
		row := y + 1 + graphH
		if swapRow {
			swap := fmt.Sprintf("swap %s / %s (%s)", formatBytes(float64(m.SwapUsed())), formatBytes(float64(m.SwapTotal)), formatPct(m.SwapPct()))
			c.Text(x, row, padRight(truncate(swap, w), w), colGray, false)
			row++
		}
		if rows >= faRows {
			row = a.drawFreeAvail(c, x, row, w, m)
		}
		if infoRow {
			info := fmt.Sprintf("buffers %s · cached %s", formatBytes(float64(m.Buffers)), formatBytes(float64(m.Cached)))
			c.Text(x, row, padRight(truncate(info, w), w), colGray, false)
		}
	})
}

// drawFreeAvail prints the two memory readings side by side: free (nothing
// is cached either) and available (what the kernel can still hand out).
// It returns the row after the one it used.
func (a *App) drawFreeAvail(c *Canvas, x, row, w int, m MemStats) int {
	freeWord, availWord := "free", "available"
	if w < 52 {
		availWord = "avail"
	}
	if w >= 44 {
		half := (w - 3) / 2
		drawKV(c, x, row, freeWord, formatBytes(float64(m.Free)), m.FreePct())
		drawKV(c, x+half+3, row, availWord, formatBytes(float64(m.Available)), m.AvailPct())
		return row + 1
	}
	drawKV(c, x, row, freeWord, formatBytes(float64(m.Free)), m.FreePct())
	drawKV(c, x, row+1, availWord, formatBytes(float64(m.Available)), m.AvailPct())
	return row + 2
}

// drawKV writes "label value (pct)" with the number highlighted.
func drawKV(c *Canvas, x, y int, label, value string, pct float64) {
	c.Text(x, y, label+" ", colGray, false)
	xx := x + len([]rune(label)) + 1
	c.Text(xx, y, value, colWhite, false)
	xx += len([]rune(value))
	c.Text(xx, y, " ("+formatPct(pct)+")", colGray, false)
}

func (a *App) drawNet(c *Canvas, r Rect) {
	a.box(c, r, "net", false, func(c *Canvas, x, y, w, h int) {
		if a.snap == nil || h < 1 || w < 10 {
			return
		}
		ifaces := a.snap.Ifaces
		if len(ifaces) > 3 {
			ifaces = ifaces[:3]
		}
		if len(ifaces) == 0 {
			c.Text(x, y, "no interfaces", colGray, false)
			if h >= 2 {
				total := fmt.Sprintf("total   ↓ %-11s ↑ %-11s", formatRate(a.snap.Net.Rx), formatRate(a.snap.Net.Tx))
				c.Text(x, y+h-1, padRight(total, w), colWhite, true)
			}
			return
		}
		// The total keeps the last row, the graph one row when there is room,
		// everything else goes to the per-interface lines.
		maxIfaces := h - 1
		if maxIfaces < 1 {
			maxIfaces = 1
		}
		rowsUsed := 0
		for _, it := range ifaces {
			if rowsUsed >= maxIfaces {
				break
			}
			line := fmt.Sprintf("%-8s ↓ %-11s ↑ %-11s", truncate(it.Name, 8), formatRate(it.Rx), formatRate(it.Tx))
			c.Text(x, y+rowsUsed, padRight(line, w), colGray, false)
			rowsUsed++
		}
		total := fmt.Sprintf("total   ↓ %-11s ↑ %-11s", formatRate(a.snap.Net.Rx), formatRate(a.snap.Net.Tx))
		if h >= 2 {
			c.Text(x, y+h-1, padRight(total, w), colWhite, true)
		}
		graphH := h - rowsUsed - 1
		if graphH > 0 {
			peak := historyPeak(a.netHist)
			c.Graph(x, y+rowsUsed, w, graphH, a.netHist, peak, colCyan)
		}
	})
}

func (a *App) drawDisk(c *Canvas, r Rect) {
	a.box(c, r, "disk", false, func(c *Canvas, x, y, w, h int) {
		if a.snap == nil || h < 1 || w < 10 {
			return
		}
		ioLine := fmt.Sprintf("r %s  w %s", formatRate(a.snap.Disk.Read), formatRate(a.snap.Disk.Write))
		c.Text(x, y, padRight(ioLine, w), colGray, false)
		mounts := a.snap.Mounts
		maxMounts := h - 1
		if maxMounts < 0 {
			maxMounts = 0
		}
		if len(mounts) > maxMounts {
			mounts = mounts[:maxMounts]
		}
		rowsUsed := 1
		for _, m := range mounts {
			if rowsUsed >= h {
				break
			}
			pct := m.UsedPct()
			// Target plus sizes, but always leave room for the bar and the
			// percentage column on the right.
			targetW := clampInt(w-12, 6, 20)
			label := fmt.Sprintf("%s %s/%s", truncate(m.Target, targetW), formatBytes(float64(m.Used)), formatBytes(float64(m.Total)))
			barX := x + len([]rune(label)) + 1
			barW := x + w - barX - 6 // room for the percentage column
			if barW < 4 {
				barW = 4
			}
			c.Text(x, y+rowsUsed, label, colGray, false)
			c.HBar(barX, y+rowsUsed, barW, pct/100, usageColor(pct), colDarkGray)
			c.Text(x+w-5, y+rowsUsed, padLeft(formatPct(pct), 5), colGray, false)
			rowsUsed++
		}
		graphH := h - rowsUsed
		if graphH > 0 {
			c.Graph(x, y+rowsUsed, w, graphH, a.diskHist, historyPeak(a.diskHist), colYellow)
		}
	})
}

func (a *App) drawProcs(c *Canvas, r Rect) {
	title := fmt.Sprintf("processes: %d", a.snapProcsN())
	focused := true
	a.box(c, r, title, focused, func(c *Canvas, x, y, w, h int) {
		list := a.visibleProcs()
		if h < 1 {
			return
		}
		// Header row.
		cols := procColumns(w)
		c.Text(x, y, renderProcRow(cols, "PID", "USER", "CPU%", "MEM%", "RSS", "COMMAND"), colWhite, true)
		if h < 2 {
			return
		}
		rows := h - 1
		// Keep the selection visible.
		if a.sel < a.offset {
			a.offset = a.sel
		}
		if a.sel >= a.offset+rows {
			a.offset = a.sel - rows + 1
		}
		if a.offset < 0 {
			a.offset = 0
		}
		for i := 0; i < rows; i++ {
			idx := a.offset + i
			if idx >= len(list) {
				break
			}
			p := list[idx]
			row := renderProcRow(cols,
				strconv.Itoa(p.PID), p.User, fmt.Sprintf("%.1f", p.CPU),
				fmt.Sprintf("%.1f", p.MemPct), formatBytes(float64(p.RSS)), p.Command)
			if idx == a.sel {
				if a.noColor {
					row = ">" + row[1:]
					c.Text(x, y+1+i, padRight(row, w), colWhite, true)
				} else {
					c.TextBg(x, y+1+i, padRight(row, w), colWhite, colBlue, false)
				}
			} else {
				fg := colDefault
				switch p.State {
				case 'R':
					fg = colGreen
				case 'Z':
					fg = colRed
				}
				c.Text(x, y+1+i, padRight(row, w), fg, false)
			}
		}
	})
}

func (a *App) snapProcsN() int {
	if a.snap == nil {
		return 0
	}
	return a.snap.ProcsN
}

// procColumns distributes the available width over the table columns.
type columns struct {
	pid, user, cpu, mem, rss, cmd int
}

func procColumns(w int) columns {
	cols := columns{pid: 7, user: 9, cpu: 6, mem: 6, rss: 9}
	cols.cmd = w - procRowFixed(cols)
	if cols.cmd < 8 {
		// Drop the user column first when space is tight.
		cols.user = 0
		cols.cmd = w - procRowFixed(cols)
	}
	if cols.cmd < 8 {
		cols.rss = 0
		cols.cmd = w - procRowFixed(cols)
	}
	return cols
}

// procRowFixed is the width consumed by every column except the command.
func procRowFixed(c columns) int {
	n := c.pid + c.cpu + c.mem
	if c.user > 0 {
		n += c.user + 1
	}
	if c.rss > 0 {
		n += c.rss
	}
	return n
}

func renderProcRow(c columns, pid, user, cpu, mem, rss, cmd string) string {
	var b strings.Builder
	b.WriteString(padLeft(pid, c.pid))
	if c.user > 0 {
		b.WriteString(" ")
		b.WriteString(padRight(truncate(user, c.user-1), c.user))
	}
	b.WriteString(padLeft(cpu, c.cpu))
	b.WriteString(padLeft(mem, c.mem))
	if c.rss > 0 {
		b.WriteString(padRight(" "+rss, c.rss))
	}
	if c.cmd > 0 {
		b.WriteString(" ")
		b.WriteString(padRight(cmd, c.cmd-1))
	}
	return b.String()
}

// drawHelp shows the key map in a centered box.
func (a *App) drawHelp(c *Canvas) {
	lines := []string{
		"systop — help",
		"",
		"q, Ctrl+C      quit",
		"p              pause / resume",
		"↑/↓, j/k       move selection",
		"PgUp/PgDn      page",
		"Home/End       first / last process",
		"s              cycle sort (cpu, mem, pid, name)",
		"r              reverse sort order",
		"/ or f         filter processes",
		"x              kill selected (choose signal)",
		"[ / ]          slower / faster refresh (100 ms - 5 s)",
		"h or ?         this help",
		"",
		"Green = running, red = zombie.",
	}
	w := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > w {
			w = n
		}
	}
	boxW, boxH := w+4, len(lines)+2
	x, y := (c.W-boxW)/2, (c.H-boxH)/2
	if y < 0 {
		y = 0
	}
	c.Fill(x, y, boxW, boxH, ' ', colDefault, colDefault)
	c.Box(x, y, boxW, boxH, "help", colCyan, true)
	for i, l := range lines {
		c.Text(x+2, y+1+i, padRight(l, boxW-4), colWhite, i == 0)
	}
}

// drawKillDialog asks which signal to send to the selected process.
func (a *App) drawKillDialog(c *Canvas) {
	list := a.visibleProcs()
	if a.sel >= len(list) {
		return
	}
	p := list[a.sel]
	boxW, boxH := 44, len(killSignals)+5
	if boxW > c.W-4 {
		boxW = c.W - 4
	}
	x, y := (c.W-boxW)/2, (c.H-boxH)/2
	if y < 1 {
		y = 1
	}
	c.Fill(x, y, boxW, boxH, ' ', colDefault, colDefault)
	c.Box(x, y, boxW, boxH, "kill process", colRed, true)
	c.Text(x+2, y+1, padRight(fmt.Sprintf("pid %d  %s", p.PID, truncate(p.Command, boxW-16)), boxW-4), colWhite, true)
	for i, s := range killSignals {
		row := y + 3 + i
		text := "  " + s.name
		if i == a.killSig {
			c.TextBg(x+1, row, padRight("▶ "+s.name, boxW-2), colWhite, colRed, true)
		} else {
			c.Text(x+1, row, padRight(text, boxW-2), colGray, false)
		}
	}
	c.Text(x+2, y+boxH-2, padRight("Enter — send, Esc — cancel", boxW-4), colGray, false)
}

// usageColor maps a percentage to a traffic-light color.
func usageColor(pct float64) Color {
	switch {
	case pct >= 90:
		return colRed
	case pct >= 70:
		return colYellow
	case pct >= 40:
		return colGreen
	default:
		return colCyan
	}
}

// historyPeak returns a smoothed peak so the graph does not rescale on every
// single spike.
func historyPeak(hist []float64) float64 {
	peak := 0.0
	for _, v := range hist {
		if v > peak {
			peak = v
		}
	}
	if peak <= 0 {
		return 1
	}
	return peak * 1.1
}
