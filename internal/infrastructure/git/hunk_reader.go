package git

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/change"
)

const utf8Replacement = "�"

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// parseHunks reads a one-file patch: each "@@ -a,b +c,d @@" header (a missing count is 1) followed by exactly that many
// old and new lines; "\ No newline at end of file" marks the line before it. A type change (symlink and file) is
// printed by git as two diff blocks, a deletion then an addition: their hunks follow each other. An empty line inside a
// hunk is an empty unchanged line.
func parseHunks(patch string) ([]change.DiffHunkDto, error) {
	reader := hunkReader{hunks: []change.DiffHunkDto{}, inFileHeader: true}
	for _, line := range strings.Split(patch, "\n") {
		read := reader.ReadHeaderLine
		if reader.IsInHunk() {
			read = reader.ReadHunkLine
		}
		if err := read(line); err != nil {
			return nil, err
		}
	}
	if reader.IsInHunk() {
		return nil, fmt.Errorf("git diff: hunk shorter than its header says")
	}
	return reader.hunks, nil
}

// hunkReader is how far a patch has been read.
type hunkReader struct {
	hunks []change.DiffHunkDto
	// oldRemaining and newRemaining are the lines the last hunk's header still promises.
	oldRemaining int
	newRemaining int
	inFileHeader bool
}

// IsInHunk reports whether the last hunk still has lines to come.
func (r *hunkReader) IsInHunk() bool {
	return r.oldRemaining != 0 || r.newRemaining != 0
}

// ReadHeaderLine reads a line outside a hunk.
func (r *hunkReader) ReadHeaderLine(line string) error {
	match := hunkHeader.FindStringSubmatch(line)
	switch {
	case match != nil:
		hunk := change.DiffHunkDto{OldStart: atoiOr(match[1], 0), OldCount: atoiOr(match[2], 1), NewStart: atoiOr(match[3], 0), NewCount: atoiOr(match[4], 1)}
		r.hunks = append(r.hunks, hunk)
		r.oldRemaining, r.newRemaining, r.inFileHeader = hunk.OldCount, hunk.NewCount, false
	case strings.HasPrefix(line, "diff --git "):
		r.inFileHeader = true
	case r.inFileHeader || line == "":
	case strings.HasPrefix(line, `\`):
		r.markNoFinalNewline()
	default:
		return fmt.Errorf("git diff: hunk longer than its header says")
	}
	return nil
}

// ReadHunkLine reads a line of the last hunk.
func (r *hunkReader) ReadHunkLine(line string) error {
	hunk := &r.hunks[len(r.hunks)-1]
	switch {
	case strings.HasPrefix(line, `\`):
		r.markNoFinalNewline()
	case strings.HasPrefix(line, " "):
		hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindUnchanged, Text: validText(line)})
		r.oldRemaining--
		r.newRemaining--
	case line == "" && r.oldRemaining > 0 && r.newRemaining > 0:
		hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindUnchanged})
		r.oldRemaining--
		r.newRemaining--
	case strings.HasPrefix(line, "-"):
		hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindRemoved, Text: validText(line)})
		r.oldRemaining--
	case strings.HasPrefix(line, "+"):
		hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindAdded, Text: validText(line)})
		r.newRemaining--
	default:
		return fmt.Errorf("git diff: unexpected patch line %q", line)
	}
	if r.oldRemaining < 0 || r.newRemaining < 0 {
		return fmt.Errorf("git diff: hunk longer than its header says")
	}
	return nil
}

// markNoFinalNewline marks the last line of the last hunk, if it has any.
func (r *hunkReader) markNoFinalNewline() {
	if hunk := &r.hunks[len(r.hunks)-1]; len(hunk.Lines) > 0 {
		hunk.Lines[len(hunk.Lines)-1].NoFinalNewline = true
	}
}

func validText(line string) string {
	return strings.ToValidUTF8(line[1:], utf8Replacement)
}

func atoiOr(text string, fallback int) int {
	if text == "" {
		return fallback
	}
	number, _ := strconv.Atoi(text)
	return number
}
