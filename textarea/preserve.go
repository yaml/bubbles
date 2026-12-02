package textarea

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"github.com/yaml/bubbles/v2/internal/memoization"
)

// SetPreserveInput controls whether new input bypasses sanitization.
// The default is false. When enabled, tabs, carriage returns, control
// characters and invalid UTF-8 bytes survive Value and SelectedText.
// Controls and invalid bytes are displayed as visible placeholders;
// they are never emitted as terminal control sequences.
// Preserved input wraps at grapheme boundaries without rewriting whitespace.
// CharLimit, MaxLines and MaxContentHeight still apply.
func (m *Model) SetPreserveInput(enabled bool) {
	m.preserveInput = enabled
	m.cache = memoization.NewMemoCache[line, [][]rune](maxLines)
}

// SetTabDisplay sets the printable text used for each preserved tab.
// The default is four spaces. Tabs remain one editable buffer position,
// regardless of their display width. Empty, zero-width, invalid UTF-8,
// and control-containing strings are rejected without changing the setting.
func (m *Model) SetTabDisplay(display string) error {
	if !utf8.ValidString(display) || uniseg.StringWidth(display) == 0 {
		return fmt.Errorf("tab display must have positive width and valid UTF-8")
	}
	for _, r := range display {
		if unicode.IsControl(r) {
			return fmt.Errorf("tab display must not contain control characters")
		}
	}
	m.tabDisplay = display
	m.cache = memoization.NewMemoCache[line, [][]rune](maxLines)
	return nil
}

// inputRunes reserves surrogate code points, which cannot occur in valid UTF-8,
// for invalid bytes. A byte and an actual replacement character stay distinct.
func (m Model) inputRunes(s string) []rune {
	if !m.preserveInput {
		return []rune(s)
	}
	var out []rune
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 1 {
			r = 0xDC00 + rune(s[0])
		}
		out = append(out, r)
		s = s[size:]
	}
	return out
}

func bufferString(runes []rune) string {
	var out strings.Builder
	for _, r := range runes {
		if r >= 0xDC80 && r <= 0xDCFF {
			out.WriteByte(byte(r - 0xDC00))
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func containsSpecialInput(runes []rune) bool {
	for _, r := range runes {
		if unicode.IsControl(r) || r >= 0xDC80 && r <= 0xDCFF {
			return true
		}
	}
	return false
}

func (m Model) displayText(runes []rune) string {
	var out strings.Builder
	for _, r := range runes {
		switch {
		case r == '\t':
			if m.tabDisplay == "" {
				out.WriteString("    ")
			} else {
				out.WriteString(m.tabDisplay)
			}
		case r == '\r':
			out.WriteRune('␍')
		case unicode.IsControl(r) || r >= 0xDC80 && r <= 0xDCFF:
			out.WriteRune(utf8.RuneError)
		default:
			out.WriteRune(r)
		}
	}
	return out.String()
}

func (m Model) displayWidth(runes []rune) int {
	return uniseg.StringWidth(m.displayText(runes))
}

// wrapPreserved retains every buffer position and never splits a grapheme.
// Unlike sanitized word wrapping, whitespace is not replaced with spaces.
func (m Model) wrapPreserved(runes []rune, width int) [][]rune {
	width = max(1, width)
	lines := [][]rune{{}}
	cells, offset := 0, 0
	for g := uniseg.NewGraphemes(string(runes)); g.Next(); {
		count := len(g.Runes())
		cluster := runes[offset : offset+count]
		offset += count
		size := m.displayWidth(cluster)
		if cells > 0 && cells+size > width {
			lines = append(lines, []rune{})
			cells = 0
		}
		lines[len(lines)-1] = append(lines[len(lines)-1], cluster...)
		cells += size
	}
	if cells >= width {
		lines = append(lines, []rune{})
	}
	// The final space is a cursor position, not part of the stored value.
	lines[len(lines)-1] = append(lines[len(lines)-1], ' ')
	return lines
}

func (m Model) displayColumnIndex(runes []rune, column int) int {
	if column <= 0 {
		return 0
	}
	cells, offset := 0, 0
	for g := uniseg.NewGraphemes(string(runes)); g.Next(); {
		count := len(g.Runes())
		size := m.displayWidth(runes[offset : offset+count])
		if cells+size > column {
			return offset
		}
		cells += size
		offset += count
	}
	return len(runes)
}

func (m Model) lineNumberDigits() int {
	if m.MaxHeight > 0 {
		return numDigits(m.MaxHeight)
	}
	return numDigits(max(1, len(m.value)))
}

// SetCursorPosition moves to a logical buffer position, clears the selection,
// and scrolls the cursor into view. PositionAt converts mouse coordinates.
func (m *Model) SetCursorPosition(pos Position) {
	m.manualScroll = false
	m.ClearSelection()
	m.moveCursorTo(pos)
	m.SetCursorColumn(m.col)
	m.repositionView()
}

// ScrollContent moves the viewport by visual rows without moving the cursor.
// Background updates retain this offset. Keyboard input follows the cursor.
func (m *Model) ScrollContent(rows int) {
	m.viewport.SetContent(m.view())
	m.manualScroll = true
	m.viewport.SetYOffset(clamp(m.viewport.YOffset()+rows, 0,
		max(0, m.totalLineCount()-m.viewport.Height())))
}

// ContentHeight reports the number of visual rows, including soft wraps.
func (m Model) ContentHeight() int { return m.totalLineCount() }
