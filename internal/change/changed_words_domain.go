package change

import (
	"unicode"
	"unicode/utf8"
)

// token is one word, whitespace run or single character of a line, with its byte offsets. Its weight is the number of
// runes it counts when lines are compared: whitespace counts nothing.
type token struct {
	text       string
	start      int
	end        int
	weight     int
	whitespace bool
}

// tokenList is a line's tokens in order, or some of them.
type tokenList []token

// tokenCharacter is one character of a line, as the tokenizer classifies it.
type tokenCharacter rune

// isWord tells a character of a word: a letter, a digit or an underscore.
func (c tokenCharacter) isWord() bool {
	return unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)) || c == '_'
}

// isSpace tells a whitespace character inside a line.
func (c tokenCharacter) isSpace() bool {
	return c == ' ' || c == '\t' || c == '\r'
}

// LineVo is one line's text cut into tokens: words (letters, digits, underscores), runs of whitespace, and every other
// character on its own.
type LineVo struct {
	tokens  tokenList
	visible tokenList
}

// NewLineVo cuts the text into tokens.
func NewLineVo(text string) LineVo {
	line := LineVo{}
	for offset := 0; offset < len(text); {
		first, size := utf8.DecodeRuneInString(text[offset:])
		end := offset + size
		switch {
		case tokenCharacter(first).isWord():
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !tokenCharacter(next).isWord() {
					break
				}
				end += nextSize
			}
		case tokenCharacter(first).isSpace():
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !tokenCharacter(next).isSpace() {
					break
				}
				end += nextSize
			}
		}
		current := token{text: text[offset:end], start: offset, end: end, whitespace: tokenCharacter(first).isSpace()}
		if !current.whitespace {
			current.weight = utf8.RuneCountInString(current.text)
			line.visible = append(line.visible, current)
		}
		line.tokens = append(line.tokens, current)
		offset = end
	}
	return line
}

// ChangedWordsDomain is the words that differ between two versions of one line.
type ChangedWordsDomain struct {
	old              LineVo
	new              LineVo
	ignoreWhitespace bool
	budget           *ComparisonBudgetDomain
}

// NewChangedWordsDomain compares two lines' texts; with ignoreWhitespace a difference in whitespace is never a Changed Word.
func NewChangedWordsDomain(oldText, newText string, ignoreWhitespace bool) ChangedWordsDomain {
	return NewChangedWordsDomainOfLines(NewLineVo(oldText), NewLineVo(newText), ignoreWhitespace, nil)
}

// NewChangedWordsDomainOfLines compares two lines that are already cut into tokens. Without a budget (nil) the lines are
// always aligned exactly; with one, they are aligned exactly only while the file can still afford it, else by their
// common start and end.
func NewChangedWordsDomainOfLines(old, new LineVo, ignoreWhitespace bool, budget *ComparisonBudgetDomain) ChangedWordsDomain {
	return ChangedWordsDomain{old: old, new: new, ignoreWhitespace: ignoreWhitespace, budget: budget}
}

// affords tells whether aligning the two token lists exactly is within the budget.
func (c ChangedWordsDomain) affords(oldTokens, newTokens tokenList) bool {
	return c.budget == nil || c.budget.Spend(len(oldTokens)*len(newTokens))
}

// Similarity is twice the visible characters the lines share (by the alignment that shares the most) divided by all
// their visible characters; two lines without visible characters are alike, one without is not. It never depends on the
// whitespace setting.
func (c ChangedWordsDomain) Similarity() float64 {
	oldMatched, _ := c.old.visible.match(c.new.visible, c.affords(c.old.visible, c.new.visible))
	oldRunes, newRunes, matchedRunes := c.old.visible.weight(), c.new.visible.weight(), 0
	for index, matched := range oldMatched {
		if matched {
			matchedRunes += c.old.visible[index].weight
		}
	}
	switch {
	case oldRunes+newRunes == 0:
		return 1
	case oldRunes == 0 || newRunes == 0:
		return 0
	}
	return 2 * float64(matchedRunes) / float64(oldRunes+newRunes)
}

// Ranges is the changed stretches of the old line and of the new line, in UTF-8 byte offsets. Tokens outside the
// alignment are changed; whitespace between two changed tokens is marked with them in both whitespace settings, while
// whitespace that differs alone is a Changed Word only when whitespace is shown.
func (c ChangedWordsDomain) Ranges() (oldRanges, newRanges []WordRangeDto) {
	if c.ignoreWhitespace {
		oldMatched, newMatched := c.old.visible.match(c.new.visible, c.affords(c.old.visible, c.new.visible))
		return c.old.tokens.ranges(c.old.tokens.markChanged(c.old.tokens.spreadMatches(oldMatched), true)),
			c.new.tokens.ranges(c.new.tokens.markChanged(c.new.tokens.spreadMatches(newMatched), true))
	}
	oldMatched, newMatched := c.old.tokens.match(c.new.tokens, c.affords(c.old.tokens, c.new.tokens))
	return c.old.tokens.ranges(c.old.tokens.markChanged(oldMatched, false)),
		c.new.tokens.ranges(c.new.tokens.markChanged(newMatched, false))
}

// spreadMatches maps matches found among the visible tokens back onto all tokens; whitespace tokens stay unmatched.
func (tokens tokenList) spreadMatches(visibleMatched []bool) []bool {
	matched, visibleIndex := make([]bool, len(tokens)), 0
	for index, t := range tokens {
		if !t.whitespace {
			matched[index] = visibleMatched[visibleIndex]
			visibleIndex++
		}
	}
	return matched
}

// weight is the runes the tokens count when lines are compared.
func (tokens tokenList) weight() int {
	total := 0
	for _, t := range tokens {
		total += t.weight
	}
	return total
}

// match returns which tokens of each side (these, then the other line's) belong to the alignment that shares the most
// runes (whitespace tokens weigh nothing but still align). Unless exact is set, or when a line has too many tokens, only
// the common start and end are matched.
func (tokens tokenList) match(other tokenList, exact bool) (oldMatched, newMatched []bool) {
	oldMatched, newMatched = make([]bool, len(tokens)), make([]bool, len(other))
	prefix := 0
	for prefix < min(len(tokens), len(other)) && tokens[prefix].text == other[prefix].text {
		oldMatched[prefix], newMatched[prefix] = true, true
		prefix++
	}
	suffix := 0
	for suffix < min(len(tokens), len(other))-prefix &&
		tokens[len(tokens)-1-suffix].text == other[len(other)-1-suffix].text {
		oldMatched[len(tokens)-1-suffix], newMatched[len(other)-1-suffix] = true, true
		suffix++
	}
	if !exact || len(tokens) > exactTokenLimit || len(other) > exactTokenLimit {
		return oldMatched, newMatched
	}

	oldMiddle, newMiddle := tokens[prefix:len(tokens)-suffix], other[prefix:len(other)-suffix]
	// shared[row*width+column] is the most runes oldMiddle[row:] and newMiddle[column:] can share.
	width := len(newMiddle) + 1
	shared := make([]int32, (len(oldMiddle)+1)*width)
	for row := len(oldMiddle) - 1; row >= 0; row-- {
		for column := len(newMiddle) - 1; column >= 0; column-- {
			if oldMiddle[row].text == newMiddle[column].text {
				shared[row*width+column] = shared[(row+1)*width+column+1] + int32(oldMiddle[row].weight)
			} else {
				shared[row*width+column] = max(shared[(row+1)*width+column], shared[row*width+column+1])
			}
		}
	}
	for row, column := 0, 0; row < len(oldMiddle) && column < len(newMiddle); {
		switch {
		case oldMiddle[row].text == newMiddle[column].text:
			oldMatched[prefix+row], newMatched[prefix+column] = true, true
			row++
			column++
		case shared[(row+1)*width+column] > shared[row*width+column+1]:
			row++
		case shared[(row+1)*width+column] < shared[row*width+column+1]:
			column++
		case oldMiddle[row].whitespace && !newMiddle[column].whitespace:
			// Equal alignments: keep the whitespace aligned and let the word be the changed one.
			column++
		default:
			row++
		}
	}
	return oldMatched, newMatched
}

// markChanged marks every token outside the alignment (whitespace only when whitespace is shown), then the whitespace
// token that lies between two marked tokens.
func (tokens tokenList) markChanged(matched []bool, ignoreWhitespace bool) []bool {
	marked := make([]bool, len(tokens))
	for index, t := range tokens {
		marked[index] = !matched[index] && (!ignoreWhitespace || !t.whitespace)
	}
	for index := 1; index < len(tokens)-1; index++ {
		if tokens[index].whitespace && !marked[index] && marked[index-1] && marked[index+1] {
			marked[index] = true
		}
	}
	return marked
}

// ranges merges neighbouring marked tokens into byte ranges.
func (tokens tokenList) ranges(marked []bool) []WordRangeDto {
	ranges := []WordRangeDto{}
	for index, t := range tokens {
		if !marked[index] {
			continue
		}
		if last := len(ranges) - 1; last >= 0 && ranges[last].End == t.start {
			ranges[last].End = t.end
			continue
		}
		ranges = append(ranges, WordRangeDto{Start: t.start, End: t.end})
	}
	return ranges
}
