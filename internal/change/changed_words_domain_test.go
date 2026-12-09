package change

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChangedWordsDomain_WorkedExamples(t *testing.T) {
	tests := []struct {
		name             string
		oldText          string
		newText          string
		ignoreWhitespace bool
		expectedOld      []WordRangeDto
		expectedNew      []WordRangeDto
	}{
		{
			name: "a number changes", oldText: "timeout = 30", newText: "timeout = 60",
			expectedOld: []WordRangeDto{{10, 12}}, expectedNew: []WordRangeDto{{10, 12}},
		},
		{
			name: "two words change far apart", oldText: "a := compute(x, y)", newText: "b := compute(x, z)",
			expectedOld: []WordRangeDto{{0, 1}, {16, 17}}, expectedNew: []WordRangeDto{{0, 1}, {16, 17}},
		},
		{
			name: "words inserted are marked only on the added side", oldText: "sessions.Clear(ctx)", newText: "sessions.Clear(ctx, sessions.All)",
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{{18, 32}},
		},
		{
			name: "an added tab is marked with whitespace shown", oldText: "\tx = 1", newText: "\t\tx = 1",
			expectedOld: []WordRangeDto{{0, 1}}, expectedNew: []WordRangeDto{{0, 2}},
		},
		{
			name: "an added tab is no change with whitespace ignored", oldText: "\tx = 1", newText: "\t\tx = 1", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "identical lines have no words", oldText: "end", newText: "end",
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "a space between two changed words is marked with them", oldText: "foo bar", newText: "baz qux",
			expectedOld: []WordRangeDto{{0, 7}}, expectedNew: []WordRangeDto{{0, 7}},
		},
		{
			name: "a space between two changed words is marked with them when whitespace is ignored too", oldText: "foo bar", newText: "baz qux", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{0, 7}}, expectedNew: []WordRangeDto{{0, 7}},
		},
		{
			name: "two changed words joined by a space, with whitespace shown", oldText: "result = foo bar + compute(value)", newText: "result = baz qux + compute(value)",
			expectedOld: []WordRangeDto{{9, 16}}, expectedNew: []WordRangeDto{{9, 16}},
		},
		{
			name: "two changed words joined by a space, with whitespace ignored", oldText: "result = foo bar + compute(value)", newText: "result = baz qux + compute(value)", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{9, 16}}, expectedNew: []WordRangeDto{{9, 16}},
		},
		{
			name: "whitespace at the edge of a changed stretch is not marked alone when whitespace is ignored", oldText: "x = foo  ", newText: "x = bar", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{4, 7}}, expectedNew: []WordRangeDto{{4, 7}},
		},
		{
			name: "a word added in front and a word changed at the end", oldText: "a b c", newText: "x a b d",
			expectedOld: []WordRangeDto{{4, 5}}, expectedNew: []WordRangeDto{{0, 2}, {6, 7}},
		},
		{
			name: "a word removed in front and a word changed at the end", oldText: "x a b", newText: "a b d",
			expectedOld: []WordRangeDto{{0, 2}}, expectedNew: []WordRangeDto{{3, 5}},
		},
		{
			name: "moved words keep the long one aligned", oldText: "longidentifier x y z", newText: "x y z longidentifier",
			expectedOld: []WordRangeDto{{14, 20}}, expectedNew: []WordRangeDto{{0, 6}},
		},
		{
			name: "offsets are bytes of multi-byte text", oldText: "名字 = 1", newText: "名字 = 2",
			expectedOld: []WordRangeDto{{9, 10}}, expectedNew: []WordRangeDto{{9, 10}},
		},
		{
			name: "a trailing carriage return alone is no change when whitespace is ignored", oldText: "x = 1\r", newText: "x = 1", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "underscores belong to words", oldText: "max_value", newText: "max_values",
			expectedOld: []WordRangeDto{{0, 9}}, expectedNew: []WordRangeDto{{0, 10}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldRanges, newRanges := NewChangedWordsDomain(tt.oldText, tt.newText, tt.ignoreWhitespace).Ranges()

			assert.Equal(t, tt.expectedOld, oldRanges)
			assert.Equal(t, tt.expectedNew, newRanges)
		})
	}
}

func TestChangedWordsDomain_Similarity(t *testing.T) {
	tests := []struct {
		name             string
		oldText          string
		newText          string
		ignoreWhitespace bool
		minimum          float64
		maximum          float64
	}{
		{name: "identical", oldText: "abc def", newText: "abc def", minimum: 1, maximum: 1},
		{name: "login failed against attempts record", oldText: `return errors.New("login failed")`, newText: "attempts.Record(ctx, email)", minimum: 0.05, maximum: 0.2},
		{name: "one word of two", oldText: "abcd efgh", newText: "abcd xxxx", minimum: 0.5, maximum: 0.5},
		{name: "spaces are not counted", oldText: "a b", newText: "ab", minimum: 0, maximum: 0.5},
		{name: "two blank lines are alike", oldText: "  ", newText: "\t", minimum: 1, maximum: 1},
		{name: "one blank line against text is not alike", oldText: "", newText: "x", minimum: 0, maximum: 0},
		{name: "the whitespace mode does not change it", oldText: "a  b", newText: "a b", ignoreWhitespace: true, minimum: 1, maximum: 1},
		{name: "the most shared characters decide, not the most shared words", oldText: "longidentifier x y z", newText: "x y z longidentifier", minimum: 0.82, maximum: 0.83},
		{name: "the shown mode does not change it either", oldText: "a  b", newText: "a b", minimum: 1, maximum: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			similarity := NewChangedWordsDomain(tt.oldText, tt.newText, tt.ignoreWhitespace).Similarity()

			assert.GreaterOrEqual(t, similarity, tt.minimum)
			assert.LessOrEqual(t, similarity, tt.maximum)
		})
	}
}

func TestChangedWordsDomain_LongLinesOnlyTrimTheirEnds(t *testing.T) {
	prefix := strings.Repeat("a ", 600)
	oldText := prefix + "old" + " z"
	newText := prefix + "new" + " z"

	oldRanges, newRanges := NewChangedWordsDomain(oldText, newText, false).Ranges()

	assert.Equal(t, []WordRangeDto{{len(prefix), len(prefix) + 3}}, oldRanges)
	assert.Equal(t, []WordRangeDto{{len(prefix), len(prefix) + 3}}, newRanges)
}
