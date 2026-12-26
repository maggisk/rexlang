package formatter

import (
	"strings"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/lexer"
)

const (
	mostWidth = 100 // of a line
	step      = 4   // of the indentation
)

// noLayout is a panic: the printer does not understand the code. It is a mistake in this package.
type noLayout string

// printer writes tokens. Comments take care of themselves: one behind code waits for the end of the line, and one in a line of
// its own comes above the token that it stands above.
type printer struct {
	*source
	lines   []string
	line    strings.Builder
	col     int
	indent  int      // of the current line
	waiting []string // comments for the end of the line
	done    int      // up to which token the comments are written
}

// isAtStart reports whether nothing stands in the line so far.
func (p *printer) isAtStart() bool { return p.col == p.indent }

func (p *printer) write(text string) {
	p.line.WriteString(text)
	if i := strings.LastIndex(text, "\n"); i >= 0 {
		p.col = 0
		text = text[i+1:]
	}
	p.col += utf8.RuneCountInString(text)
}

// put writes one token.
func (p *printer) put(i int) {
	p.skip(i)
	p.write(p.texts[i])
}

// skip leaves out a token, but not its comments.
func (p *printer) skip(i int) {
	if i < p.done {
		return
	}
	p.done = i + 1
	for _, c := range p.comments[i] {
		if c.own { // This line has started already
			p.lines = append(p.lines, strings.Repeat(" ", p.indent)+c.text)
		} else {
			p.waiting = append(p.waiting, c.text)
		}
	}
}

// flat writes some tokens in one line.
func (p *printer) flat(from, to int) {
	for i := from; i < to; i++ {
		if p.isDropped(i) {
			p.skip(i)
			continue
		}
		if i > from && !p.tight[i] {
			p.write(" ")
		}
		p.put(i)
	}
}

// endLine finishes the current line, if there is one.
func (p *printer) endLine() {
	text := p.line.String()
	if len(p.waiting) > 0 {
		text = strings.TrimRight(text, " ") + " " + strings.Join(p.waiting, " ")
	}
	p.line.Reset()
	p.waiting = nil
	if strings.TrimSpace(text) != "" {
		p.lines = append(p.lines, strings.TrimLeft(text, " ")) // the indentation comes back below
		p.lines[len(p.lines)-1] = strings.Repeat(" ", len(text)-len(strings.TrimLeft(text, " "))) + p.lines[len(p.lines)-1]
	}
}

// newLine starts a line with some indentation for a token, with the comments and the blank lines above it.
func (p *printer) newLine(indent, next int) {
	line := int32(1)
	if next > 0 {
		line = p.tokens[next-1].At.EndLine
	}
	comments := p.comments[next]
	if next < p.done {
		comments = nil
	}
	p.done = max(p.done, next+1)
	for len(comments) > 0 && !comments[0].own {
		p.waiting = append(p.waiting, comments[0].text)
		comments = comments[1:]
	}
	p.endLine()
	blank := func(to int32) {
		for range min(to-line-1, mostBlank) {
			if len(p.lines) > 0 {
				p.lines = append(p.lines, "")
			}
		}
	}
	for _, c := range comments {
		blank(c.line)
		at := indent
		if c.col > p.tokens[next].At.Col {
			at += step // it belongs to what is above
		}
		p.lines = append(p.lines, strings.Repeat(" ", at)+c.text)
		line = c.line
	}
	blank(p.tokens[next].At.Line)
	p.line.WriteString(strings.Repeat(" ", indent))
	p.indent, p.col = indent, indent
}

// raw writes some tokens as they stand in the source, only without spaces at the end of a line, tabs and too many blank lines.
func (p *printer) raw(from, to int) {
	for i := from; i < to; i++ {
		if i > from {
			lines := strings.Split(expandTabs(p.gaps[i]), "\n")
			for j, line := range lines {
				if j < len(lines)-1 {
					line = strings.TrimRight(line, " \r")
				}
				lines[j] = line
			}
			blanks := 0
			for j, line := range lines {
				switch {
				case j == 0:
					p.write(line)
					continue
				case line == "" && j < len(lines)-1:
					if blanks++; blanks > mostBlank {
						continue
					}
				default:
					blanks = 0
				}
				p.write("\n" + line)
			}
		}
		p.write(p.texts[i])
	}
	p.done = max(p.done, to)
}

// fits reports whether some tokens fit into the current line, with something after them.
func (p *printer) fits(from, to, after int) bool {
	return p.col+p.widthOf(from, to, p.indent)+after <= mostWidth
}

// block writes what is between two brackets, with a line and a comma for each part. The first bracket is written.
func (p *printer) block(starts []int, end int, part func(i int)) {
	base := p.indent
	for i, start := range starts {
		p.newLine(base+step, start)
		part(i)
		p.write(",")
		next := end
		if i+1 < len(starts) {
			next = starts[i+1]
		}
		if p.tokens[next-1].Kind == lexer.TokComma {
			p.skip(next - 1)
		}
	}
	p.newLine(base, end)
	p.put(end)
}
