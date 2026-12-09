package review

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChangedFileDto_Label(t *testing.T) {
	tests := []struct {
		name     string
		file     ChangedFileDto
		expected string
	}{
		{"a plain file shows its base name", ChangedFileDto{Path: "web/forecast/card.tsx"}, "card.tsx"},
		{"a rename in one folder shows both base names", ChangedFileDto{Path: "web/card.css", OldPath: "web/old.css", Kind: ChangeKindRenamed}, "old.css → card.css"},
		{"a rename across folders keeps the old folder", ChangedFileDto{Path: "ui/card.css", OldPath: "web/old.css", Kind: ChangeKindRenamed}, "web/old.css → card.css"},
		{"a rename without an old path is a plain file", ChangedFileDto{Path: "ui/card.css", Kind: ChangeKindRenamed}, "card.css"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { assert.Equal(t, tt.expected, tt.file.Label()) })
	}
}

func TestChangedFileDto_StatusLetter(t *testing.T) {
	tests := []struct {
		name     string
		file     ChangedFileDto
		expected string
	}{
		{"modified", ChangedFileDto{Kind: ChangeKindModified}, "M"},
		{"added", ChangedFileDto{Kind: ChangeKindAdded}, "A"},
		{"deleted", ChangedFileDto{Kind: ChangeKindDeleted}, "D"},
		{"renamed", ChangedFileDto{Kind: ChangeKindRenamed}, "R"},
		{"a binary file is B whatever happened to it", ChangedFileDto{Kind: ChangeKindAdded, Binary: true}, "B"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { assert.Equal(t, tt.expected, tt.file.StatusLetter()) })
	}
}
