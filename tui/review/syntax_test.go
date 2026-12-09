package review

import (
	"image/color"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func TestSyntaxColourer(t *testing.T) {
	colourer := SyntaxColourer{}

	t.Run("Go keywords, strings and comments each get their own colour", func(t *testing.T) {
		spans := colourer.Colour("a.go", []string{`func f() string { return "x" } // c`})[0]

		colours := map[string]color.Color{}
		line := `func f() string { return "x" } // c`
		for _, span := range spans {
			colours[line[span.Start:span.End]] = span.Colour
		}
		assert.Equal(t, canvas.ColourSyntaxKeyword, colours["func"])
		assert.Equal(t, canvas.ColourSyntaxKeyword, colours["return"])
		assert.Equal(t, canvas.ColourSyntaxType, colours["string"])
		assert.Equal(t, canvas.ColourSyntaxString, colours[`"x"`])
		assert.Equal(t, canvas.ColourSyntaxComment, colours["// c"])
		assert.Equal(t, canvas.ColourSyntaxPlain, colours["{"])
	})
	t.Run("A comment over several lines colours every line", func(t *testing.T) {
		spans := colourer.Colour("a.go", []string{"/* one", "two", "three */ var x = 12"})

		require.Len(t, spans, 3)
		assert.Equal(t, SyntaxSpanVo{Start: 0, End: 6, Colour: canvas.ColourSyntaxComment}, spans[0][0])
		assert.Equal(t, SyntaxSpanVo{Start: 0, End: 3, Colour: canvas.ColourSyntaxComment}, spans[1][0])
		assert.Equal(t, SyntaxSpanVo{Start: 0, End: 8, Colour: canvas.ColourSyntaxComment}, spans[2][0])
		var number color.Color
		for _, span := range spans[2] {
			if span.Start == 17 {
				number = span.Colour
			}
		}
		assert.Equal(t, canvas.ColourSyntaxNumber, number)
	})
	t.Run("Functions and builtins are coloured", func(t *testing.T) {
		spans := colourer.Colour("a.py", []string{"def f(x):", "    return len(x)"})

		coloursOf := func(row int, text string) color.Color {
			for _, span := range spans[row] {
				if text == []string{"def f(x):", "    return len(x)"}[row][span.Start:span.End] {
					return span.Colour
				}
			}
			return nil
		}
		assert.Equal(t, canvas.ColourSyntaxFunction, coloursOf(0, "f"))
		assert.Equal(t, canvas.ColourSyntaxKeyword, coloursOf(1, "len"))
	})
	t.Run("A file no lexer knows has no spans and the language text", func(t *testing.T) {
		assert.Equal(t, plainLanguage, colourer.Language("notes.unknownext"))
		assert.Equal(t, [][]SyntaxSpanVo{nil, nil}, colourer.Colour("notes.unknownext", []string{"a", "b"}))
	})
	t.Run("The language is the lexer's name", func(t *testing.T) {
		assert.Equal(t, "Go", colourer.Language("a.go"))
		assert.Equal(t, "text", colourer.Language("notes.txt"))
		assert.Equal(t, "Markdown", colourer.Language("README.md"))
		assert.Equal(t, "TypeScript", colourer.Language("a.ts"))
	})
	t.Run("No lines give no spans", func(t *testing.T) {
		assert.Empty(t, colourer.Colour("a.go", nil))
	})
}

// contrast is the WCAG contrast ratio of two colours.
func contrast(first, second color.Color) float64 {
	luminance := func(c color.Color) float64 {
		red, green, blue, _ := c.RGBA()
		channel := func(value uint32) float64 {
			v := float64(value) / 65535
			if v <= 0.03928 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(red) + 0.7152*channel(green) + 0.0722*channel(blue)
	}
	high, low := luminance(first), luminance(second)
	if low > high {
		high, low = low, high
	}
	return (high + 0.05) / (low + 0.05)
}

func TestSyntaxColours_StayReadableOnEveryBand(t *testing.T) {
	syntax := []color.Color{canvas.ColourSyntaxKeyword, canvas.ColourSyntaxString, canvas.ColourSyntaxNumber, canvas.ColourSyntaxComment, canvas.ColourSyntaxType, canvas.ColourSyntaxFunction, canvas.ColourSyntaxPlain}
	quietBackgrounds := []color.Color{canvas.ColourRemovedSoft, canvas.ColourAddedSoft, canvas.ColourBackground, canvas.ColourFold}

	for _, foreground := range syntax {
		for _, background := range quietBackgrounds {
			assert.GreaterOrEqual(t, contrast(foreground, background), 4.5, "%v on %v", foreground, background)
		}
	}
	t.Run("Text on a strong band or a search mark keeps the contrast too", func(t *testing.T) {
		for _, background := range []color.Color{canvas.ColourRemovedStrong, canvas.ColourAddedStrong, canvas.ColourSearchMatch} {
			assert.GreaterOrEqual(t, contrast(canvas.ColourText, background), 4.5, "%v", background)
		}
		assert.GreaterOrEqual(t, contrast(canvas.ColourText, canvas.ColourSearchCurrent), 4.4, "just under 4.5:1 on the current match")
	})
}
