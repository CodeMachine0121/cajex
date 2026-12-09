package workspace

import (
	"errors"
	"strings"
)

// The reasons a command line is refused, shown verbatim on the bottom line.
var (
	ErrUnclosedQuote  = errors.New("the program has a quote that is not closed")
	ErrTrailingEscape = errors.New("the program ends with a backslash")
	ErrEmptyProgram   = errors.New("the program name is empty")
)

// CommandLineVo is a program and its arguments, read from one line the way a shell splits words: blanks separate
// arguments, quotes keep blanks inside one, and a backslash keeps the next character as it is. Nothing else a shell
// does applies (no variables, no wildcards), because the line is never run by a shell.
type CommandLineVo struct {
	// Program is empty for a line of blanks only.
	Program string
	// Args is never nil: a program alone has an empty list.
	Args []string
}

// ToStartAgentDto is the request to start the program with its arguments for a project, in a folder.
func (c CommandLineVo) ToStartAgentDto(projectID, workingDirectory string) StartAgentDto {
	return StartAgentDto{ProjectID: projectID, WorkingDirectory: workingDirectory, Command: c.Program, Args: c.Args}
}

// commandLineReader walks a line character by character, collecting the words.
type commandLineReader struct {
	words   []string
	word    strings.Builder
	inWord  bool
	quote   rune
	escaped bool
}

// NewCommandLineVo splits a line into the program and its arguments:
//
//	claude --model "opus 4" 'it'\''s'  →  claude, [--model, opus 4, it's]
//
// Inside double quotes a backslash escapes only \ " $ and `, as in a shell; inside single quotes nothing is escaped.
// An empty pair of quotes is an empty argument. A quote that is not closed, a backslash at the very end or an empty
// program name ("" --model opus) is refused.
func NewCommandLineVo(line string) (CommandLineVo, error) {
	var reader commandLineReader
	for _, character := range line {
		reader.read(character)
	}
	switch {
	case reader.escaped:
		return CommandLineVo{}, ErrTrailingEscape
	case reader.quote != 0:
		return CommandLineVo{}, ErrUnclosedQuote
	}
	reader.endWord()
	if len(reader.words) == 0 {
		return CommandLineVo{Args: []string{}}, nil
	}
	if reader.words[0] == "" {
		return CommandLineVo{}, ErrEmptyProgram
	}
	return CommandLineVo{Program: reader.words[0], Args: reader.words[1:]}, nil
}

func (r *commandLineReader) read(character rune) {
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

func (r *commandLineReader) endWord() {
	if r.inWord {
		r.words = append(r.words, r.word.String())
	}
	r.word.Reset()
	r.inWord = false
}
