package review

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// fillerLines are n unchanged lines numbered from first on both sides.
func fillerLines(first, n int) []DiffLineDto {
	lines := make([]DiffLineDto, 0, n)
	for number := first; number < first+n; number++ {
		lines = append(lines, DiffLineDto{Kind: LineUnchanged, OldNumber: number, NewNumber: number, Text: fmt.Sprintf("line %d", number)})
	}
	return lines
}

// sampleLogin is the sample of the design: a change on line 15, a 2-for-1 change on 18, a fold of 34 lines and a last
// change; 11 unchanged lines come before line 12.
func sampleLogin() (FileChangeDto, []DiffLineDto) {
	file := ChangedFileDto{Path: "internal/auth/login.go", Kind: ChangeKindModified, AddedLines: 4, RemovedLines: 3}
	first := ChangedSectionDto{Lines: []DiffLineDto{
		{Kind: LineUnchanged, OldNumber: 12, NewNumber: 12, Text: "func Login(ctx context.Context) error {"},
		{Kind: LineUnchanged, OldNumber: 13, NewNumber: 13, Text: "\tuser, err := users.Find(ctx)"},
		{Kind: LineUnchanged, OldNumber: 14, NewNumber: 14, Text: "\tif err != nil {"},
		{Kind: LineRemoved, OldNumber: 15, Text: "\t\treturn errors.New(\"login failed\")", ChangedWords: []WordRangeDto{{Start: 9, End: 35}}},
		{Kind: LineAdded, NewNumber: 15, Text: "\t\treturn ErrUnknownEmail", ChangedWords: []WordRangeDto{{Start: 9, End: 24}}},
		{Kind: LineUnchanged, OldNumber: 16, NewNumber: 16, Text: "\t}"},
		{Kind: LineUnchanged, OldNumber: 17, NewNumber: 17, Text: "\tif !user.Matches() {"},
		{Kind: LineRemoved, OldNumber: 18, Text: "\t\treturn errors.New(\"login failed\")"},
		{Kind: LineAdded, NewNumber: 18, Text: "\t\tattempts.Record(ctx)"},
		{Kind: LineAdded, NewNumber: 19, Text: "\t\treturn ErrWrongPassword"},
		{Kind: LineUnchanged, OldNumber: 19, NewNumber: 20, Text: "\t}"},
		{Kind: LineUnchanged, OldNumber: 20, NewNumber: 21, Text: "}"},
		{Kind: LineUnchanged, OldNumber: 21, NewNumber: 22, Text: ""},
	}}
	return FileChangeDto{File: file, Sections: []ChangedSectionDto{first}}, nil
}

// settlePage feeds a command's results back into the page until nothing more comes.
func settlePage(page *ReviewPage, cmd tea.Cmd) {
	for depth := 0; depth < 8 && cmd != nil; depth++ {
		var next []tea.Cmd
		for _, msg := range tuitest.MessagesOf(cmd) {
			next = append(next, page.Update(msg))
		}
		cmd = tea.Batch(next...)
	}
}

// screenOf is the page as plain text.
func screenOf(page *ReviewPage, width, height int) string {
	return ansi.Strip(page.View(width, height))
}

var anyContext = mock.Anything
