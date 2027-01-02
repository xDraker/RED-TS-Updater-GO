package main

import "strconv"

// Layout uses device-independent pixels; native Win32 controls are positioned
// from scaled rectangle edges, not from an unreadably scaled-down fixed form.
type layoutRect struct{ X, Y, W, H int }
type layoutPlan struct {
	Rects  map[string]layoutRect
	Height int
}
type formLayoutState struct {
	Mode                             int
	Reference, Zip, Selector, POList bool
}

func minLayout(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func maxLayout(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func layoutScale(n, dpi int) int {
	if dpi <= 0 {
		dpi = 96
	}
	return (n*dpi + 48) / 96
}
func layoutUnscale(n, dpi int) int {
	if dpi <= 0 {
		dpi = 96
	}
	return n * 96 / dpi
}

func mainFormLayout(width, height int, state formLayoutState) layoutPlan {
	const gap = 8
	margin := 12
	if width < 340 {
		margin = 8
	}
	inner := maxLayout(1, width-2*margin)
	plan := layoutPlan{Rects: map[string]layoutRect{}}
	y := margin
	add := func(id string, x, top, w, h int) { plan.Rects[id] = layoutRect{x, top, maxLayout(1, w), h} }
	row := func(ids []string, h int) {
		w := maxLayout(1, (inner-gap*(len(ids)-1))/len(ids))
		for i, id := range ids {
			left := margin + i*(w+gap)
			ww := w
			if i == len(ids)-1 {
				ww = margin + inner - left
			}
			add(id, left, y, ww, h)
		}
		y += h + gap
	}
	tabs := []string{"tab0", "tab1", "tab2", "tab3"}
	if inner >= 600 {
		row(tabs, 34)
	} else {
		row(tabs[:2], 34)
		row(tabs[2:], 34)
	}
	// Longer Spanish labels wrap before the input, independently of the button.
	labelHeight := 22
	if inner < 680 {
		labelHeight = 34
	}
	if inner < 430 {
		labelHeight = 48
	}
	field := func(i int) {
		n := strconv.Itoa(i)
		add("label"+n, margin, y, inner, labelHeight)
		y += labelHeight + 2
		browse := minLayout(118, inner/3)
		add("field"+n, margin, y, inner-browse-gap, 30)
		add("browse"+n, margin+inner-browse, y, browse, 30)
		y += 30 + gap
	}
	field(0)
	if state.Mode == 3 {
		add("rosterLabel", margin, y, inner, labelHeight)
		y += labelHeight + 2
		add("roster", margin, y, inner, 30)
		y += 30 + gap
	} else if state.Reference {
		field(1)
	}
	field(2)
	if state.Mode != 0 {
		row([]string{"out0", "out1", "out2"}, 32)
	}
	if state.Zip {
		row([]string{"zip"}, 28)
	}
	switch state.Mode {
	case 1:
		row([]string{"auto8"}, 28)
	case 2:
		row([]string{"include8"}, 28)
	case 3:
		if inner >= 700 {
			row([]string{"po0", "po1"}, 30)
		} else {
			row([]string{"po0"}, 30)
			row([]string{"po1"}, 30)
		}
		row([]string{"po2"}, 30)
	}
	if state.Selector {
		if inner >= 450 {
			w := maxLayout(140, inner/3)
			add("select", margin, y, inner-w-gap, 32)
			add("refresh", margin+inner-w, y, w, 32)
			y += 32 + gap
		} else {
			row([]string{"select"}, 32)
			row([]string{"refresh"}, 32)
		}
	}
	if inner >= 540 {
		stop := maxLayout(142, inner/3)
		add("process", margin, y, inner-stop-gap, 42)
		add("stop", margin+inner-stop, y, stop, 42)
		y += 42 + gap
	} else {
		row([]string{"process"}, 42)
		row([]string{"stop"}, 38)
	}
	statusHeight := 26
	if inner < 430 {
		statusHeight = 38
	}
	add("status", margin, y, inner, statusHeight)
	y += statusHeight
	add("progress", margin, y, inner, 10)
	y += 10 + gap
	add("logLabel", margin, y, inner, 22)
	y += 22 + gap
	if state.POList {
		row([]string{"poAll"}, 30)
		add("poList", margin, y, inner, maxLayout(115, height-y-margin))
	} else {
		add("log", margin, y, inner, maxLayout(115, height-y-margin))
	}
	plan.Height = maxLayout(height, y+maxLayout(115, height-y-margin)+margin)
	return plan
}

func poPickerLayout(width, height, count int) layoutPlan {
	const margin, gap = 12, 8
	inner := maxLayout(1, width-2*margin)
	y := margin
	plan := layoutPlan{Rects: map[string]layoutRect{}}
	add := func(id string, x, top, w, h int) { plan.Rects[id] = layoutRect{x, top, maxLayout(1, w), h} }
	label := 26
	if inner < 400 {
		label = 42
	}
	add("title", margin, y, inner, label)
	y += label + gap
	pair := func(a, b string, h int) {
		w := (inner - gap) / 2
		add(a, margin, y, w, h)
		add(b, margin+w+gap, y, inner-w-gap, h)
		y += h + gap
	}
	pair("all", "none", 32)
	columns := 1
	if inner >= 400 {
		columns = 2
	}
	w := (inner - gap*(columns-1)) / columns
	for i := 0; i < count; i++ {
		x := margin + (i%columns)*(w+gap)
		add("choice"+strconv.Itoa(i), x, y+(i/columns)*32, w, 30)
	}
	y += ((count+columns-1)/columns)*32 + gap
	pair("accept", "cancel", 34)
	plan.Height = maxLayout(height, y+margin)
	return plan
}
