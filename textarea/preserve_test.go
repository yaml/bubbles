package textarea

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
)

func TestPreservedLosslessInput(t *testing.T) {
	input := strings.Repeat("key: \"a\tb\"\r\n", 150) + "invalid: \xff\xfe\n"
	m := newPreservedTextarea(t)
	m.CharLimit = 0
	m.SetValue(input)
	if m.Value() != input {
		t.Fatal("input changed or truncated")
	}
	m.CursorEnd()
	m.InsertString("tail\t")
	if !strings.Contains(m.Value(), "\xff\xfe") || !strings.Contains(m.Value(), "tail\t") {
		t.Fatal("editing lost bytes")
	}
}

func TestPreservedClickScrolledWrappedLines(t *testing.T) {
	m := newPreservedTextarea(t)
	m.CharLimit = 0
	m.SetWidth(20)
	m.SetHeight(3)
	m.SetValue("first\nsecond\nthird\nfourth\nfifth")
	m.row = 4
	m.CursorStart()
	m.repositionView()
	top := m.viewport.YOffset()
	clickPreserved(&m, 8, 0)
	if m.row != top {
		t.Fatalf("click row %d, want %d", m.row, top)
	}
	m.SetValue(strings.Repeat("x", 50) + "\nlast")
	m.row = 0
	m.CursorStart()
	m.repositionView()
	clickPreserved(&m, m.promptWidth+4, 1)
	if m.row != 0 || m.col == 0 {
		t.Fatal("wrapped click missed continuation")
	}
}

func TestPreservedGotoTopAfterLoadingLongInput(t *testing.T) {
	m := newPreservedTextarea(t)
	m.CharLimit = 0
	m.SetWidth(30)
	m.SetHeight(5)
	input := "first line\n" + strings.Repeat("more lines\n", 50)
	m.SetValue(input)
	m.View()
	m.repositionView()
	if m.viewport.YOffset() == 0 {
		t.Fatal("expected loaded input to scroll to end")
	}
	m.SetCursorPosition(Position{})
	m.SetWidth(20)
	m.SetHeight(4)
	m.repositionView()
	if m.Line() != 0 || m.col != 0 || m.viewport.YOffset() != 0 {
		t.Fatal("cursor and viewport should start at line one")
	}
	if m.Value() != input {
		t.Fatal("navigation changed input")
	}
}

func TestPreservedManualScrollSurvivesBackgroundUpdates(t *testing.T) {
	m := newPreservedTextarea(t)
	m.CharLimit = 0
	m.SetWidth(30)
	m.SetHeight(4)
	input := "FIRST\n" + strings.Repeat("middle\n", 40) + "LAST"
	m.SetValue(input)
	m.SetCursorPosition(Position{})
	m.Focus()
	m.ScrollContent(100)
	offset := m.viewport.YOffset()
	m, _ = m.Update(nil)
	if offset == 0 || m.viewport.YOffset() != offset || !strings.Contains(ansi.Strip(m.View()), "LAST") {
		t.Fatal("background update reset manual scroll")
	}
	if m.Value() != input {
		t.Fatal("scroll changed input")
	}
	m.ScrollContent(-100)
	if m.viewport.YOffset() != 0 || !strings.Contains(ansi.Strip(m.View()), "FIRST") {
		t.Fatal("cannot scroll back to top")
	}
}

func TestPreservedTwoColumnTabs(t *testing.T) {
	m := newPreservedTextarea(t)
	m.Prompt = ""
	m.ShowLineNumbers = false
	m.SetWidth(20)
	m.SetHeight(4)
	m.SetValue("\tb: 123\n  next")
	m.row = 0
	m.SetCursorColumn(1)
	if m.LineInfo().CharOffset != 2 {
		t.Fatal("tab cursor offset", m.LineInfo())
	}
	if !strings.Contains(ansi.Strip(m.View()), "⟶ b: 123") {
		t.Fatal("tab does not render in two columns", m.View())
	}
	m.CursorDown()
	if m.col != 2 {
		t.Fatal("vertical cursor did not retain display column", m.col)
	}
	m.CursorUp()
	if m.col != 1 {
		t.Fatal("vertical cursor did not account for tab", m.col)
	}
	for x, want := range []int{0, 0, 1, 2} {
		clickPreserved(&m, x, 0)
		if m.col != want {
			t.Fatalf("click %d: got %d, want %d", x, m.col, want)
		}
	}
	if m.Value() != "\tb: 123\n  next" {
		t.Fatal("display changed raw tabs")
	}
	for _, row := range m.memoizedWrap([]rune("\t\t\t\t"), 4) {
		if m.displayWidth(row) > 5 {
			t.Fatal("tabs exceed wrap width", row)
		}
	}
}

func TestPreservedBracketedPastePreservesBytes(t *testing.T) {
	m := newPreservedTextarea(t)
	m.CharLimit = 0
	m.Focus()
	input := "key:\r\n\tvalue: \xff\x00\n"
	m, _ = m.Update(tea.PasteMsg{Content: input})
	if m.Value() != input {
		t.Fatalf("paste changed bytes: %q", m.Value())
	}
}

func newPreservedTextarea(t *testing.T) Model {
	t.Helper()
	m := New()
	m.MaxHeight = 0
	m.MaxLines = 0
	m.MaxWidth = 0
	m.SetPreserveInput(true)
	if err := m.SetTabDisplay("⟶ "); err != nil {
		t.Fatal(err)
	}
	return m
}

func clickPreserved(m *Model, x, y int) {
	m.SetCursorPosition(m.PositionAt(x, y))
}

func TestPreservedSelectionAndControls(t *testing.T) {
	m := newPreservedTextarea(t)
	text := "x\xff\xfe\r\n\t\x1b[31m\x00�"
	m.SetValue(text)
	m.SelectAll()
	if m.SelectedText() != text {
		t.Fatalf("selection lost bytes: %q", m.SelectedText())
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "�[31m") || !strings.Contains(view, "␍") {
		t.Fatalf("controls were interpreted or hidden: %q", view)
	}
	if strings.Contains(view, "\x00") || strings.Contains(view, "\r") || strings.Contains(view, "\x1b") {
		t.Fatalf("raw controls in display: %q", view)
	}
	m.SetCursorPosition(Position{Row: 0, Col: 2})
	m.Focus()
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.Value() != "x\xfe\r\n\t\x1b[31m\x00�" {
		t.Fatalf("delete lost adjacent bytes: %q", m.Value())
	}
}

func TestPreservedTabDisplayValidation(t *testing.T) {
	m := newPreservedTextarea(t)
	for _, display := range []string{"", "\t", "\x1b[31m", "\xff", "\n"} {
		if err := m.SetTabDisplay(display); err == nil {
			t.Fatalf("accepted %q", display)
		}
	}
	m.SetValue("\t")
	if !strings.Contains(ansi.Strip(m.View()), "⟶ ") {
		t.Fatal("invalid setter changed display")
	}
}

func TestPreservedLineNumberGrowth(t *testing.T) {
	m := newPreservedTextarea(t)
	m.Prompt = ""
	m.SetWidth(20)
	m.SetValue(strings.Repeat("a\n", 1000))
	m.SetCursorPosition(Position{})
	if m.lineNumberDigits() != 4 {
		t.Fatal("gutter did not grow")
	}
	if m.width != 14 {
		t.Fatalf("content width = %d", m.width)
	}
	m.SetValue("a")
	if m.width != 17 {
		t.Fatalf("gutter did not shrink: %d", m.width)
	}
}

func TestPreservedGraphemeCoordinates(t *testing.T) {
	m := newPreservedTextarea(t)
	m.Prompt = ""
	m.ShowLineNumbers = false
	m.SetWidth(20)
	text := "\t👩‍💻é界\xff"
	m.SetValue(text)
	for _, position := range []struct{ x, col int }{{0, 0}, {1, 0}, {2, 1}, {3, 1}, {4, 4}, {5, 6}, {6, 6}, {7, 7}} {
		if got := m.PositionAt(position.x, 0).Col; got != position.col {
			t.Fatalf("column %d: got %d, want %d", position.x, got, position.col)
		}
	}
	m.SelectAll()
	if m.SelectedText() != text {
		t.Fatal("selection altered graphemes")
	}
}

func TestSanitizationRemainsDefault(t *testing.T) {
	m := New()
	m.SetValue("a\tb\r\nc\x00")
	if strings.ContainsAny(m.Value(), "\t\r\x00") {
		t.Fatalf("default input not sanitized: %q", m.Value())
	}
}

func TestPreservedEveryByteRoundTrip(t *testing.T) {
	m := newPreservedTextarea(t)
	m.ShowLineNumbers = false
	m.Prompt = ""
	m.SetWidth(8)
	m.SetHeight(3)
	raw := make([]byte, 256)
	for i := range raw {
		raw[i] = byte(i)
	}
	input := string(raw)
	m.SetValue(input)
	if m.Value() != input {
		t.Fatal("SetValue changed byte sequence")
	}
	m.SelectAll()
	if m.SelectedText() != input {
		t.Fatal("SelectedText changed byte sequence")
	}
	m.ClearSelection()
	// Exercise wrapping, rendering, and coordinate conversion on raw controls.
	_ = m.View()
	for y := range m.ContentHeight() {
		position := m.PositionAt(2, y)
		m.SetCursorPosition(position)
		_ = m.View()
	}
	if m.Value() != input {
		t.Fatal("rendering or navigation changed bytes")
	}
}

func TestPreservedInputRespectsLimits(t *testing.T) {
	m := newPreservedTextarea(t)
	m.CharLimit = 3
	m.SetValue("a\tbmore")
	if m.Value() != "a\tb" {
		t.Fatalf("character limit: %q", m.Value())
	}
	m.CharLimit = 0
	m.MaxLines = 2
	m.SetValue("one\ntwo\nthree")
	if m.Value() != "one\ntwo" {
		t.Fatalf("line limit: %q", m.Value())
	}
}

func TestPreservedDisplayChangesInvalidateWrapping(t *testing.T) {
	m := newPreservedTextarea(t)
	m.Prompt = ""
	m.ShowLineNumbers = false
	m.SetWidth(5)
	m.SetValue("\t\t")
	before := m.ContentHeight()
	if err := m.SetTabDisplay("    "); err != nil {
		t.Fatal(err)
	}
	if m.ContentHeight() <= before {
		t.Fatal("cached wrapping used old tab width")
	}
	m.SetPreserveInput(false)
	// Changing the insertion policy must not emit already stored controls.
	m.SetValue("safe")
	m.InsertString("\t")
	if strings.Contains(m.Value(), "\t") {
		t.Fatal("sanitization was not restored")
	}
}

func TestPreservedUnlimitedLines(t *testing.T) {
	m := newPreservedTextarea(t)
	input := strings.Repeat("x\n", 10001)
	m.SetValue(input)
	if m.Value() != input {
		t.Fatal("unlimited document was truncated")
	}
}
