package gui

import (
	"strings"
	"testing"
	"time"
)

func TestLogSelectionAcrossWrappedAndLogicalLines(t *testing.T) {
	d := navigationDashboard(t)
	d.logWidth, d.logHeight = 4, 6
	d.buffer.append([]byte("ab\x1b[31m界e\u0301fg\x1b[0m\nsecond\nend"), time.Time{})
	d.follow = true
	d.logViewport = logViewport{rows: d.visibleLogs(), firstRow: 1}

	d.beginLogSelection(0, 0) // eviction banner isn't selectable
	d.extendLogSelection(3, 1)
	if d.logSelection.active() || !d.follow {
		t.Fatal("banner started a drag")
	}

	d.beginLogSelection(2, 3) // 'c' in "second"
	if d.logSelection.active() || !d.follow {
		t.Fatal("a click should not select text or pause follow")
	}
	d.extendLogSelection(3, 1) // second cell of 界, dragging backwards
	if d.follow {
		t.Fatal("drag did not pause follow")
	}
	const want = "界e\u0301fg\nsec"
	if got := d.logSelection.text(d.buffer.lines); got != want {
		t.Fatalf("selected %q, want %q", got, want)
	}
	for i, wantHighlight := range []string{"界", "e\u0301fg", "sec"} {
		row := d.logViewport.rows[i]
		got := d.logSelection.highlight(row)
		if !strings.Contains(got, "\x1b[0;37;44m"+wantHighlight) || plain(got) != plain(row.text) {
			t.Fatalf("incorrect row %d highlight: %q", i, got)
		}
	}
	d.resizeLogs(7)
	if got := d.logSelection.text(d.buffer.lines); got != want {
		t.Fatalf("resize shifted selection to %q", got)
	}
	if !d.dismissLogSelection() || d.dismissLogSelection() {
		t.Fatal("dismiss should clear the selection once")
	}
}

func TestLogSelectionInvalidatedWhenBufferCoordinatesChange(t *testing.T) {
	d := navigationDashboard(t)
	d.logWidth, d.logHeight = 10, 4
	d.buffer.append([]byte("first\nsecond\n"), time.Time{})
	d.logViewport = logViewport{rows: d.visibleLogs()}
	d.beginLogSelection(0, 0)
	d.extendLogSelection(1, 0)
	if !d.logSelection.active() {
		t.Fatal("selection did not start")
	}
	d.trimLogView(d.buffer.append([]byte(strings.Repeat("x\n", MaxBufferLines)), time.Time{}))
	if d.logSelection != nil || len(d.logViewport.rows) != 0 {
		t.Fatal("eviction retained stale selection coordinates")
	}
}
