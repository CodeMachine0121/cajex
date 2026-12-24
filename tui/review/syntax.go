package review

import (
	"image/color"
	"slices"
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

// syntaxColourVo is the colour of one kind of token.
type syntaxColourVo struct {
	colour  color.Color
	applies func(token chroma.TokenType) bool
}

// syntaxColours says which colour a kind of token gets, the first that applies; any other token gets none.
var syntaxColours = []syntaxColourVo{
	{canvas.ColourSyntaxType, func(token chroma.TokenType) bool {
		return token == chroma.KeywordType || token == chroma.NameClass || token == chroma.NameNamespace
	}},
	{canvas.ColourSyntaxKeyword, func(token chroma.TokenType) bool {
		return token.InCategory(chroma.Keyword) || token == chroma.NameBuiltin || token == chroma.NameBuiltinPseudo
	}},
	{canvas.ColourSyntaxString, func(token chroma.TokenType) bool { return token.InSubCategory(chroma.LiteralString) }},
	{canvas.ColourSyntaxNumber, func(token chroma.TokenType) bool { return token.InSubCategory(chroma.LiteralNumber) }},
	{canvas.ColourSyntaxComment, func(token chroma.TokenType) bool { return token.InCategory(chroma.Comment) }},
	{canvas.ColourSyntaxFunction, func(token chroma.TokenType) bool { return token == chroma.NameFunction }},
	{canvas.ColourSyntaxPlain, func(token chroma.TokenType) bool {
		return token.InCategory(chroma.Operator) || token.InCategory(chroma.Punctuation)
	}},
}

// SyntaxSpanVo is the colour of a byte range within one line.
type SyntaxSpanVo struct {
	Start  int
	End    int
	Colour color.Color
}

// Covers is true for a byte inside the span.
func (s SyntaxSpanVo) Covers(position int) bool { return position >= s.Start && position < s.End }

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
		kind := slices.IndexFunc(syntaxColours, func(kind syntaxColourVo) bool { return kind.applies(token.Type) })
		for index, part := range strings.Split(token.Value, "\n") {
			if index > 0 {
				lineIndex, column = lineIndex+1, 0
			}
			if kind >= 0 && part != "" && lineIndex < len(lines) {
				spans[lineIndex] = append(spans[lineIndex], SyntaxSpanVo{Start: column, End: column + len(part), Colour: syntaxColours[kind].colour})
			}
			column += len(part)
		}
	}
	return spans
}
