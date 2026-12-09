package review

import (
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// plainLanguage names a file no lexer knows.
const plainLanguage = "text"

// chromaPlainName is what chroma calls its lexer for plain text files.
const chromaPlainName = "plaintext"

// SyntaxSpanVo is the colour of a byte range within one line.
type SyntaxSpanVo struct {
	Start  int
	End    int
	Colour color.Color
}

// SyntaxColourer turns a file's text into syntax colours. It holds no state.
type SyntaxColourer struct{}

// Language is the lexer's name for the file name, "text" when no lexer matches.
func (SyntaxColourer) Language(path string) string {
	lexer := lexers.Match(path)
	if lexer == nil || lexer.Config().Name == chromaPlainName {
		return plainLanguage
	}
	name := lexer.Config().Name
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(first)) + name[size:]
}

// Colour tokenises a whole version at once, so multi-line strings and comments colour correctly, and returns the spans
// of every line. A file no lexer knows, or a lexer that fails, gives no spans.
func (SyntaxColourer) Colour(path string, lines []string) [][]SyntaxSpanVo {
	spans := make([][]SyntaxSpanVo, len(lines))
	lexer := lexers.Match(path)
	if lexer == nil || len(lines) == 0 {
		return spans
	}
	iterator, err := chroma.Coalesce(lexer).Tokenise(nil, strings.Join(lines, "\n")+"\n")
	if err != nil {
		return spans
	}
	lineIndex, column := 0, 0
	for _, token := range iterator.Tokens() {
		colour, coloured := syntaxColourOf(token.Type)
		for index, part := range strings.Split(token.Value, "\n") {
			if index > 0 {
				lineIndex, column = lineIndex+1, 0
			}
			if coloured && part != "" && lineIndex < len(lines) {
				spans[lineIndex] = append(spans[lineIndex], SyntaxSpanVo{Start: column, End: column + len(part), Colour: colour})
			}
			column += len(part)
		}
	}
	return spans
}

func syntaxColourOf(tokenType chroma.TokenType) (color.Color, bool) {
	switch {
	case tokenType == chroma.KeywordType, tokenType == chroma.NameClass, tokenType == chroma.NameNamespace:
		return canvas.ColourSyntaxType, true
	case tokenType.InCategory(chroma.Keyword), tokenType == chroma.NameBuiltin, tokenType == chroma.NameBuiltinPseudo:
		return canvas.ColourSyntaxKeyword, true
	case tokenType.InSubCategory(chroma.LiteralString):
		return canvas.ColourSyntaxString, true
	case tokenType.InSubCategory(chroma.LiteralNumber):
		return canvas.ColourSyntaxNumber, true
	case tokenType.InCategory(chroma.Comment):
		return canvas.ColourSyntaxComment, true
	case tokenType == chroma.NameFunction:
		return canvas.ColourSyntaxFunction, true
	case tokenType.InCategory(chroma.Operator), tokenType.InCategory(chroma.Punctuation):
		return canvas.ColourSyntaxPlain, true
	}
	return nil, false
}
