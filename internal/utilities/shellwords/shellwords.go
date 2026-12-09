// Package shellwords splits one line into words the way a shell does, without running a shell: blanks separate words,
// quotes keep blanks inside one, and a backslash keeps the next character as it is. Nothing else a shell does applies
// (no variables, no wildcards). It is a pure, stateless parser shared by every place that reads a command line: the
// TUI's program field and the Daemon's extra options for spawned agents.
package shellwords

import (
	"errors"
	"strings"
)

// The reasons a line is refused; their text is shown to the Developer as it is.
var (
	ErrUnclosedQuote  = errors.New("a quote is not closed")
	ErrTrailingEscape = errors.New("the line ends with a backslash")
)

// wordReader walks a line character by character, collecting the words.
type wordReader struct {
	words   []string
	word    strings.Builder
	inWord  bool
	quote   rune
	escaped bool
}

// Split cuts the line into words:
//
//	claude --model "opus 4" 'it'\''s'  →  [claude, --model, opus 4, it's]
//
// Inside double quotes a backslash escapes only \ " $ and `, as in a shell; inside single quotes nothing is escaped.
// An empty pair of quotes is an empty word. A line of blanks has no words (never nil). A quote that is not closed or a
// backslash at the very end is refused.
func Split(line string) ([]string, error) {
	reader := wordReader{words: []string{}}
	for _, character := range line {
		reader.read(character)
	}
	switch {
	case reader.escaped:
		return nil, ErrTrailingEscape
	case reader.quote != 0:
		return nil, ErrUnclosedQuote
	}
	reader.endWord()
	return reader.words, nil
}

func (r *wordReader) read(character rune) {
	switch {
	case r.escaped:
		if r.quote == '"' && !strings.ContainsRune(`\"$`+"`", character) {
			r.word.WriteRune('\\')
		}
		r.word.WriteRune(character)
		r.escaped = false
	case r.quote == '\'':
		if character == '\'' {
			r.quote = 0
		} else {
			r.word.WriteRune(character)
		}
	case character == '\\':
		r.inWord, r.escaped = true, true
	case r.quote == '"':
		if character == '"' {
			r.quote = 0
		} else {
			r.word.WriteRune(character)
		}
	case character == '"' || character == '\'':
		r.inWord, r.quote = true, character
	case character == ' ' || character == '\t' || character == '\n':
		r.endWord()
	default:
		r.inWord = true
		r.word.WriteRune(character)
	}
}

func (r *wordReader) endWord() {
	if r.inWord {
		r.words = append(r.words, r.word.String())
	}
	r.word.Reset()
	r.inWord = false
}
