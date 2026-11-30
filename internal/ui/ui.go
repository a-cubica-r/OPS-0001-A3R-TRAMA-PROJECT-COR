// Package ui is the only layer that adds style to the output: levels, symbols,
// tables and progress. Messages still come from i18n; exit codes never change.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// Level is the semantic level of a line.
type Level int

const (
	Info Level = iota
	Detail
	OK
	Warn
	Error
)

const (
	ansiReset  = "\x1b[0m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiRed    = "\x1b[31m"
	ansiGray   = "\x1b[90m"
)

// Printer writes styled output to two streams.
type Printer struct {
	Out        io.Writer
	Err        io.Writer
	ColorOut   bool
	ColorErr   bool
	Progress   bool
	progressOn bool
}

// New returns a printer. Color is enabled per stream only when the caller has
// already checked that the stream is a terminal.
func New(out, err io.Writer, colorOut, colorErr bool) *Printer {
	return &Printer{Out: out, Err: err, ColorOut: colorOut, ColorErr: colorErr}
}

// ColorCapable reports whether w is a terminal that can show ANSI colors. It
// enables virtual-terminal processing on Windows as a side effect.
func ColorCapable(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return enableVT(file)
}

// Info writes a plain line to Out.
func (p *Printer) Info(text string) {
	p.writeLine(p.Out, Info, p.ColorOut, text)
}

// Detail writes a gray (or plain) line to Out.
func (p *Printer) Detail(text string) {
	p.writeLine(p.Out, Detail, p.ColorOut, text)
}

// OK writes a success line to Out.
func (p *Printer) OK(text string) {
	p.writeLine(p.Out, OK, p.ColorOut, text)
}

// Warn writes a warning line to Err.
func (p *Printer) Warn(text string) {
	p.writeLine(p.Err, Warn, p.ColorErr, text)
}

// Error writes an error line to Err.
func (p *Printer) Error(text string) {
	p.writeLine(p.Err, Error, p.ColorErr, text)
}

// Prompt writes a plain line to Err (questions and their context).
func (p *Printer) Prompt(text string) {
	fmt.Fprintln(p.Err, text)
}

func (p *Printer) writeLine(w io.Writer, level Level, color bool, text string) {
	if level == Detail && color {
		fmt.Fprintf(w, "%s%s%s\n", ansiGray, text, ansiReset)
		return
	}
	if symbol := p.symbol(level, color); symbol != "" {
		fmt.Fprintf(w, "%s %s\n", symbol, text)
		return
	}
	fmt.Fprintln(w, text)
}

func (p *Printer) symbol(level Level, color bool) string {
	switch level {
	case OK:
		if color {
			return ansiGreen + "✓" + ansiReset
		}
		return "[ok]"
	case Warn:
		if color {
			return ansiYellow + "⚠" + ansiReset
		}
		return "[warn]"
	case Error:
		if color {
			return ansiRed + "✗" + ansiReset
		}
		return "[error]"
	default:
		return ""
	}
}

// Table writes aligned rows to Out using two spaces between columns. Widths
// are measured in runes.
func (p *Printer) Table(rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, 0)
	for _, row := range rows {
		for i, cell := range row {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			if w := utf8.RuneCountInString(cell); w > widths[i] {
				widths[i] = w
			}
		}
	}

	var b strings.Builder
	for _, row := range rows {
		b.Reset()
		for i, cell := range row {
			b.WriteString(cell)
			if i < len(row)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
			}
		}
		fmt.Fprintln(p.Out, b.String())
	}
}

// StartProgress writes a progress notice to Err when progress is enabled.
func (p *Printer) StartProgress(text string) {
	if !p.Progress {
		return
	}
	p.progressOn = true
	fmt.Fprintf(p.Err, "\r… %s", text)
}

// StopProgress clears the current progress notice.
func (p *Printer) StopProgress() {
	if !p.progressOn {
		return
	}
	p.progressOn = false
	fmt.Fprint(p.Err, "\r"+strings.Repeat(" ", 60)+"\r")
}
