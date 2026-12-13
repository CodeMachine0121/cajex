package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const conversationSummariesFile = ".gemini/antigravity-cli/conversation_summaries.db"

// conversationSummary reads only the two columns Cajex needs from Antigravity's conversation store.
type conversationSummary struct {
	ConversationID string `gorm:"column:conversation_id"`
	WorkspaceURIs  string `gorm:"column:workspace_uris"`
}

func (conversationSummary) TableName() string {
	return "conversation_summaries"
}

// readConversationSummaries opens Antigravity's SQLite store read-only and returns every recorded summary. A missing
// store file or a missing conversation_summaries table is treated as an empty list without error; any other read error
// (unreadable, corrupt or busy store) is returned.
func readConversationSummaries(ctx context.Context, dbPath string) ([]conversationSummary, error) {
	if _, err := os.Stat(dbPath); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	dsn := (&url.URL{Scheme: "file", Path: dbPath, RawQuery: "mode=ro"}).String()
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	defer func() { _ = sqlDB.Close() }()
	sqlDB.SetMaxOpenConns(1)

	scoped := db.WithContext(ctx)
	if _, err := scoped.Migrator().GetTables(); err != nil {
		return nil, err
	}
	if !scoped.Migrator().HasTable(&conversationSummary{}) {
		return nil, nil
	}
	var rows []conversationSummary
	if err := scoped.Select("conversation_id", "workspace_uris").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// matchesWorkspace reports whether workspaceURIsJSON (a JSON array of file:// URIs) contains workingDirectory after
// resolving symlinks on both sides.
func matchesWorkspace(workspaceURIsJSON, workingDirectory string) bool {
	if workingDirectory == "" || workspaceURIsJSON == "" {
		return false
	}
	var uris []string
	if err := json.Unmarshal([]byte(workspaceURIsJSON), &uris); err != nil {
		return false
	}
	target := canonicalFolder(workingDirectory)
	for _, rawURI := range uris {
		parsed, err := url.Parse(rawURI)
		if err != nil || parsed.Scheme != "file" {
			continue
		}
		if canonicalFolder(parsed.Path) == target {
			return true
		}
	}
	return false
}

func canonicalFolder(path string) string {
	cleaned := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return filepath.Clean(resolved)
	}
	return cleaned
}
