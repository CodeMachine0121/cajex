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
	boardIdentityBytes = 6
	boardIDPrefix      = "brd-"
)

// Business errors for Boards.
var (
	ErrBoardNameBlank          = domainerror.New(domainerror.InvalidArgument, "board name must not be blank")
	ErrBoardNameNotAFolderName = domainerror.New(domainerror.InvalidArgument, "board name must be usable as a folder name (no /, \\, . or ..)")
	ErrBoardNameTaken          = domainerror.New(domainerror.AlreadyExists, "board name already taken")
	ErrBoardNotFound           = domainerror.New(domainerror.NotFound, "board not found")
	ErrBoardClosed             = domainerror.New(domainerror.FailedPrecondition, "board is closed")
	ErrBoardRequired           = domainerror.New(domainerror.InvalidArgument, "name a board for the agent (open one first)")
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
	return BoardNameVo{name: trimmed, key: strings.ToLower(trimmed)}, nil
}

// Name is the Board's display name (trimmed).
func (n BoardNameVo) Name() string { return n.name }

// Key is the case-insensitive lookup key of the Board name.
func (n BoardNameVo) Key() string { return n.key }

// BoardDomain is one Board and the rules of its life. Every Board is opened by the Developer (or by an agent naming it
// for a teammate), and any Board can be closed; a Project may have none.
type BoardDomain struct {
	id        string
	projectID string
	name      string
	nameKey   string
	createdAt time.Time
	closedAt  *time.Time
}

// NewBoardDomain creates a new persisted Board for a Project with a fresh identifier.
func NewBoardDomain(projectID string, name BoardNameVo, now time.Time) (BoardDomain, error) {
	if projectID == "" {
		return BoardDomain{}, ErrProjectRequired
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

// ID is the Board's identifier.
func (b BoardDomain) ID() string { return b.id }

// ProjectID is the Project the Board belongs to.
func (b BoardDomain) ProjectID() string { return b.projectID }

// Name is the Board's display name.
func (b BoardDomain) Name() string { return b.name }

// NameKey is the Board's case-insensitive lookup key.
func (b BoardDomain) NameKey() string { return b.nameKey }

// IsClosed reports whether this Board has been closed.
func (b BoardDomain) IsClosed() bool { return b.closedAt != nil }

// Close marks the Board closed at now.
func (b *BoardDomain) Close(now time.Time) {
	b.closedAt = &now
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
