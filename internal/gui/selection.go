package gui

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/jesseduffield/gocui"
	"github.com/mattn/go-runewidth"
)

// Keep selection coordinates in logical lines and display columns so resizing
// can rewrap the view without changing what will be copied.
type logPoint struct{ line, column int }

func (p logPoint) before(other logPoint) bool {
	return p.line < other.line || p.line == other.line && p.column < other.column
}

type logCell struct{ start, end logPoint }
type logSelection struct {
	anchor     logCell
	start, end logPoint // half-open range, ordered even for a backwards drag
}

type logViewport struct {
	rows      []wrappedLogRow // last rendered rows, not the current buffer tail
	firstRow  int             // excludes the optional eviction banner
	trimEpoch uint64
}

func (row wrappedLogRow) cell(x int) logCell {
	column := 0
	for _, r := range plain(row.text) {
		width := runewidth.RuneWidth(r)
		if width > 0 && x < column+width {
			return logCell{logPoint{row.line, row.column + column}, logPoint{row.line, row.column + column + width}}
		}
		column += width
	}
	end := logPoint{row.line, row.column + column}
	return logCell{end, end} // padding after the text
}

func (d *dashboard) beginLogSelection(x, y int) {
	d.logSelection = nil
	y -= d.logViewport.firstRow
	if !d.logPaneFocused() || y < 0 || y >= len(d.logViewport.rows) || x < 0 || x >= d.logWidth {
		return
	}
	d.logSelection = &logSelection{anchor: d.logViewport.rows[y].cell(x)}
}

func (d *dashboard) extendLogSelection(x, y int) {
	s := d.logSelection
	rows := d.logViewport.rows
	if s == nil || !d.logPaneFocused() || d.searchEditing || len(rows) == 0 {
		return
	}
	y -= d.logViewport.firstRow
	if y < 0 {
		x, y = 0, 0
	} else if y >= len(rows) {
		x, y = d.logWidth, len(rows)-1
	}
	cell := rows[y].cell(x)
	s.start, s.end = s.anchor.start, s.anchor.end
	if cell.start.before(s.start) {
		s.start = cell.start
	}
	if s.end.before(cell.end) {
		s.end = cell.end
	}
	d.follow = false
}

func (s *logSelection) active() bool { return s != nil && s.start.before(s.end) }

func (d *dashboard) dismissLogSelection() bool {
	if !d.logPaneFocused() || !d.logSelection.active() {
		return false
	}
	d.logSelection = nil
	return true
}

// byteAtColumn only splits at the start of a visible rune, keeping combining
// marks with the preceding glyph. Range endpoints are on cell boundaries.
func byteAtColumn(text string, target int) int {
	if target <= 0 {
		return 0
	}
	column := 0
	for i, r := range text {
		if width := runewidth.RuneWidth(r); width > 0 {
			if column >= target {
				return i
			}
			column += width
		}
	}
	return len(text)
}

func (s *logSelection) highlight(row wrappedLogRow) string {
	if !s.active() || row.line < s.start.line || row.line > s.end.line {
		return row.text
	}
	text := plain(row.text)
	span := textSpan{0, len(text)}
	if row.line == s.start.line {
		span.start = byteAtColumn(text, s.start.column-row.column)
	}
	if row.line == s.end.line {
		span.end = byteAtColumn(text, s.end.column-row.column)
	}
	if span.start >= span.end {
		return row.text
	}
	return highlightSpans(logLine{text: row.text}, []textSpan{span}, "\x1b[0;37;44m").text
}

func (s *logSelection) text(lines []logLine) string {
	if !s.active() || s.end.line >= len(lines) {
		return ""
	}
	var out strings.Builder
	for i := s.start.line; i <= s.end.line; i++ {
		if i > s.start.line {
			out.WriteByte('\n')
		}
		text := plain(lines[i].text)
		start, end := 0, len(text)
		if i == s.start.line {
			start = byteAtColumn(text, s.start.column)
		}
		if i == s.end.line {
			end = byteAtColumn(text, s.end.column)
		}
		out.WriteString(text[start:end])
	}
	return out.String()
}

func (d *dashboard) yankLogs() {
	if !d.logPaneFocused() {
		return
	}
	text := d.logSelection.text(d.buffer.lines)
	if text == "" {
		d.notify("Drag over log text to select it")
		return
	}
	tty, ok := gocui.Screen.Tty()
	if !ok {
		d.notify("Terminal clipboard unavailable")
		return
	}
	// Use the UI's TTY even if stdout is redirected. Base64 keeps log bytes
	// from being interpreted as terminal controls inside the clipboard request.
	if _, err := fmt.Fprintf(tty, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text))); err != nil {
		d.notify("Clipboard: " + err.Error())
		return
	}
	d.logSelection = nil
	d.notify("Sent selection to terminal clipboard")
}
