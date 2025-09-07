package indent

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

// _ ensure exported interfaces compile compliance where relevant
var _ = fmt.Printf

// Mode defines the indentation enforcement mode.
type Mode int

const (
	_          Mode = iota // 0 reserved; start enums at 1
	ModeTabs               // 1
	ModeSpaces             // 2
)

// Stats describes leading indentation composition.
type Stats struct {
	Tabs   int
	Spaces int
}

// String implements a human-friendly description for check mode output.
func (s Stats) String() string { // nolint:ireturn
	var parts []string
	if s.Tabs > 0 {
		if s.Tabs == 1 {
			parts = append(parts, "1 tab")
		} else {
			parts = append(parts, fmt.Sprintf("%d tabs", s.Tabs))
		}
	}
	if s.Spaces > 0 {
		if s.Spaces == 1 {
			parts = append(parts, "1 space")
		} else {
			parts = append(parts, fmt.Sprintf("%d spaces", s.Spaces))
		}
	}
	if len(parts) == 0 {
		return "0"
	}
	return strings.Join(parts, ", ")
}

// AnalyzeLeading returns the count of leading tabs and spaces.
func AnalyzeLeading(line []byte) (tabs int, spaces int) {
	for _, b := range line {
		if b == '\t' {
			tabs++
			continue
		}
		if b == ' ' {
			spaces++
			continue
		}
		break
	}
	return
}

// ConvertLeading converts leading indentation based on the mode and size.
// For ModeTabs: convert every N leading spaces into a tab, leaving remainder spaces.
// If original had leading tabs and spaces, treat tabs as N spaces then convert to minimal tabs+spaces.
// For ModeSpaces: convert each leading tab to N spaces; preserve leading spaces.
func ConvertLeading(line []byte, mode Mode, size int) (out []byte, changed bool) {
	tabs, spaces := AnalyzeLeading(line)
	switch mode {
	case ModeTabs:
		// Treat tabs as N spaces, then convert as many groups of N to tabs
		totalSpaces := tabs*size + spaces
		newTabs := totalSpaces / size
		remSpaces := totalSpaces % size
		// Build new prefix
		var buf bytes.Buffer
		for i := 0; i < newTabs; i++ {
			buf.WriteByte('\t')
		}
		for i := 0; i < remSpaces; i++ {
			buf.WriteByte(' ')
		}
		out = append(buf.Bytes(), line[tabs+spaces:]...)
		changed = !(newTabs == tabs && remSpaces == spaces)
		return
	case ModeSpaces:
		// Replace each leading tab by N spaces, keep spaces as is
		var buf bytes.Buffer
		for i := 0; i < tabs; i++ {
			for j := 0; j < size; j++ {
				buf.WriteByte(' ')
			}
		}
		for i := 0; i < spaces; i++ {
			buf.WriteByte(' ')
		}
		out = append(buf.Bytes(), line[tabs+spaces:]...)
		// Changed if any tabs existed
		changed = tabs > 0
		return
	default:
		// Unknown mode: return unchanged
		return line, false
	}
}

// ConvertBuffer processes a full file buffer, converting line by line.
func ConvertBuffer(in []byte, mode Mode, size int) (out []byte, changed bool) {
	rdr := bytes.NewReader(in)
	s := bufio.NewScanner(rdr)
	s.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var buf bytes.Buffer
	var anyChanged bool
	for s.Scan() {
		line := s.Bytes()
		converted, did := ConvertLeading(line, mode, size)
		if did {
			anyChanged = true
		}
		buf.Write(converted)
		buf.WriteByte('\n')
	}
	// If input didn't end with newline, Scanner drops; preserve original
	if len(in) > 0 && in[len(in)-1] != '\n' {
		// Remove the extra newline we added
		b := buf.Bytes()
		if len(b) > 0 && b[len(b)-1] == '\n' {
			b = b[:len(b)-1]
		}
		return b, anyChanged
	}
	return buf.Bytes(), anyChanged
}
