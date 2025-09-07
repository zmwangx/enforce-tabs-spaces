package indent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnalyzeLeading(t *testing.T) {
	tabs, spaces := AnalyzeLeading([]byte("\t\t  foo"))
	assert.Equal(t, 2, tabs)
	assert.Equal(t, 2, spaces)

	tabs, spaces = AnalyzeLeading([]byte("noindent"))
	assert.Equal(t, 0, tabs)
	assert.Equal(t, 0, spaces)
}

func TestConvertLeadingToTabs(t *testing.T) {
	// simple spaces only
	out, changed := ConvertLeading([]byte("        foo"), ModeTabs, 4)
	assert.True(t, changed)
	assert.Equal(t, "\t\tfoo", string(out))

	// mixed tabs and spaces: 1 tab + 2 spaces with N=4 => treat as 6 spaces => 1 tab + 2 spaces
	out, changed = ConvertLeading([]byte("\t  foo"), ModeTabs, 4)
	assert.False(t, changed)
	assert.Equal(t, "\t  foo", string(out))

	// non-multiple spaces: 6 spaces, N=4 => 1 tab + 2 spaces
	out, changed = ConvertLeading([]byte("      foo"), ModeTabs, 4)
	assert.True(t, changed)
	assert.Equal(t, "\t  foo", string(out))
}

func TestConvertLeadingToSpaces(t *testing.T) {
	// tabs only
	out, changed := ConvertLeading([]byte("\t\tfoo"), ModeSpaces, 2)
	assert.True(t, changed)
	assert.Equal(t, "    foo", string(out))

	// mixed
	out, changed = ConvertLeading([]byte("\t  foo"), ModeSpaces, 4)
	assert.True(t, changed)
	assert.Equal(t, "      foo", string(out))
}

func TestConvertBufferPreservesTrailingNewline(t *testing.T) {
	in := []byte("    a\n\tb\nend\n")
	out, changed := ConvertBuffer(in, ModeTabs, 4)
	assert.True(t, changed)
	assert.Equal(t, "\ta\n\tb\nend\n", string(out))
}

func TestConvertBufferNoFinalNewline(t *testing.T) {
	in := []byte("    a\n\tb\nend")
	out, changed := ConvertBuffer(in, ModeTabs, 4)
	assert.True(t, changed)
	assert.Equal(t, "\ta\n\tb\nend", string(out))
}
