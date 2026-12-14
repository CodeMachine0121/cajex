package agent

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	// MainBoardName is the name of the virtual Board every Project always has.
	MainBoardName = "Main"

	mainBoardKey       = "main"
	boardIdentityBytes = 6
	boardIDPrefix      = "brd-"
)

// Business errors for Boards.
var (
	ErrBoardNameBlank          = domainerror.New(domainerror.InvalidArgument, "board name must not be blank")
	ErrBoardNameNotAFolderName = domainerror.New(domainerror.InvalidArgument, "board name must be usable as a folder name (no /, \\, . or ..)")
	ErrBoardNameTaken          = domainerror.New(domainerror.AlreadyExists, "board name already taken")
	ErrBoardNotFound           = domainerror.New(domainerror.NotFound, "board not found")
	ErrMainBoardNotClosable    = domainerror.New(domainerror.FailedPrecondition, "the Main board cannot be closed")
	ErrBoardClosed             = domainerror.New(domainerror.FailedPrecondition, "board is closed")
)

// BoardNameVo is a validated, normalised Board name.
type BoardNameVo struct {
	name string
	key  string
}

// NewBoardNameVo trims surrounding spaces and validates the name under the Project Display Name rules.
func NewBoardNameVo(raw string) (BoardNameVo, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return BoardNameVo{}, ErrBoardNameBlank
	}
	if trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, `/\`) {
		return BoardNameVo{}, ErrBoardNameNotAFolderName
	}
	key := strings.ToLower(trimmed)
	if key == mainBoardKey {
		trimmed = MainBoardName
	}
	return BoardNameVo{name: trimmed, key: key}, nil
}

// Name is the Board's display name (trimmed, or "Main" for the Main Board).
func (n BoardNameVo) Name() string { return n.name }

// Key is the case-insensitive lookup key of the Board name.
func (n BoardNameVo) Key() string { return n.key }

// IsMain reports whether the name refers to the Project's Main Board.
func (n BoardNameVo) IsMain() bool { return n.key == mainBoardKey }

// BoardDomain is one Board and the rules of its life. The Main Board is virtual: its id is empty and it is never
// stored or closed.
type BoardDomain struct {
	id        string
	projectID string
	name      string
	nameKey   string
	createdAt time.Time
	closedAt  *time.Time
}

// NewMainBoardDomain returns the virtual Main Board of a Project.
func NewMainBoardDomain(projectID string) BoardDomain {
	return BoardDomain{
		id:        "",
		projectID: projectID,
		name:      MainBoardName,
		nameKey:   mainBoardKey,
	}
}

// NewBoardDomain creates a new persisted Board for a Project with a fresh identifier.
func NewBoardDomain(projectID string, name BoardNameVo, now time.Time) (BoardDomain, error) {
	if projectID == "" {
		return BoardDomain{}, ErrProjectRequired
	}
	if name.IsMain() {
		return BoardDomain{}, ErrBoardNameTaken
	}
	identity := make([]byte, boardIdentityBytes)
	if _, err := rand.Read(identity); err != nil {
		return BoardDomain{}, fmt.Errorf("generate board identity: %w", err)
	}
	return BoardDomain{
		id:        boardIDPrefix + hex.EncodeToString(identity),
		projectID: projectID,
		name:      name.Name(),
		nameKey:   name.Key(),
		createdAt: now,
	}, nil
}

// ID is the Board's identifier; empty for the Main Board.
func (b BoardDomain) ID() string { return b.id }

// ProjectID is the Project the Board belongs to.
func (b BoardDomain) ProjectID() string { return b.projectID }

// Name is the Board's display name.
func (b BoardDomain) Name() string { return b.name }

// NameKey is the Board's case-insensitive lookup key.
func (b BoardDomain) NameKey() string { return b.nameKey }

// IsMain reports whether this is the virtual Main Board.
func (b BoardDomain) IsMain() bool { return b.id == "" }

// IsClosed reports whether this Board has been closed.
func (b BoardDomain) IsClosed() bool { return b.closedAt != nil }

// Close marks the Board closed at now; the Main Board cannot be closed.
func (b *BoardDomain) Close(now time.Time) error {
	if b.IsMain() {
		return ErrMainBoardNotClosable
	}
	b.closedAt = &now
	return nil
}

// ToEntity turns the Board into its persisted record.
func (b BoardDomain) ToEntity() Board {
	return Board{
		ID:        b.id,
		ProjectID: b.projectID,
		Name:      b.name,
		NameKey:   b.nameKey,
		CreatedAt: b.createdAt,
		ClosedAt:  b.closedAt,
	}
}

// ToDto turns the Board into the shape clients see.
func (b BoardDomain) ToDto() BoardDto {
	return BoardDto{
		ID:        b.id,
		ProjectID: b.projectID,
		Name:      b.name,
		CreatedAt: b.createdAt,
		ClosedAt:  b.closedAt,
	}
}
