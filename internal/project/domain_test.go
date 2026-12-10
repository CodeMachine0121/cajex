package project

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewProjectDomain(t *testing.T) {
	text := func(value string) *string { return &value }
	tests := []struct {
		name         string
		chosen       *string
		expectedName string
		expectedErr  error
	}{
		{name: "default name is the top folder's name", chosen: nil, expectedName: "shop"},
		{name: "chosen name wins", chosen: text("storefront"), expectedName: "storefront"},
		{name: "chosen name is trimmed", chosen: text("  storefront "), expectedName: "storefront"},
		{name: "blank chosen name is refused", chosen: text("   "), expectedErr: ErrProjectNameBlank},
		{name: "empty chosen name is refused", chosen: text(""), expectedErr: ErrProjectNameBlank},
		{name: "a name that climbs out of its folder is refused", chosen: text("../x"), expectedErr: ErrProjectNameNotAFolderName},
		{name: "a name holding a separator is refused", chosen: text("a/b"), expectedErr: ErrProjectNameNotAFolderName},
		{name: "a name holding a backslash is refused", chosen: text(`a\b`), expectedErr: ErrProjectNameNotAFolderName},
		{name: "the name . is refused", chosen: text("."), expectedErr: ErrProjectNameNotAFolderName},
		{name: "the name .. is refused", chosen: text(".."), expectedErr: ErrProjectNameNotAFolderName},
		{name: "a dotted name is fine", chosen: text("shop.v2"), expectedName: "shop.v2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewProjectDomain("id-1", "/w/shop", tt.chosen)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expectedName, domain.Name)
			assert.Equal(t, "/w/shop", domain.RootPath)
			assert.Equal(t, "id-1", domain.ProjectID)
		})
	}
}

func TestProjectDomain_Conversions(t *testing.T) {
	domain := ProjectDomain{ProjectID: "id-1", Name: "shop", RootPath: "/w/shop"}
	openedAt := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	assert.Equal(t, domain, domain.ToEntity().ToDomain())
	assert.Equal(t, ProjectDto{ProjectID: "id-1", Name: "shop", RootPath: "/w/shop"}, domain.ToDto(nil))
	assert.Equal(t,
		ProjectDto{ProjectID: "id-1", Name: "shop", RootPath: "/w/shop", IsOpen: true, OpenedAt: openedAt},
		domain.ToDto(&ProjectContextDomain{ProjectID: "id-1", OpenedAt: openedAt}))
}
