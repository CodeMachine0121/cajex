// Package settingsfile edits an Agent Program's own JSON settings file the way the Developer's own edits survive it.
package settingsfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// BackupSuffix names the copy of a file as it was before Cajex first changed it.
	BackupSuffix = ".cajex-backup"
	// indentation is how the programs themselves lay their files out.
	indentation = "  "
)

// ErrUnavailable says the file is missing, unreadable or not understood and was left alone.
var ErrUnavailable = errors.New("settings file unavailable")

// JSONFile is one JSON settings file of an Agent Program. It is not safe for concurrent edits: its owner serialises
// them.
type JSONFile struct {
	path string
	// createMissing makes a missing file (in a folder that exists) start as an empty object.
	createMissing bool
}

// NewJSONFile describes the file; an edit leaves a missing one alone.
func NewJSONFile(path string) JSONFile {
	return JSONFile{path: path}
}

// CreatedWhenMissing is the file, created owner-only by an edit when it is missing.
func (f JSONFile) CreatedWhenMissing() JSONFile {
	return JSONFile{path: f.path, createMissing: true}
}

// Edit reads the file (through a link, to the file it names), lets change decide on its top-level object and writes
// it back only when change reports a change. Before the change, the content as it was is kept in <path>.cajex-backup
// (owner-only, made once: a backup already there is the Developer's own content and is kept); the new content reaches
// the disk and replaces the file in one rename, keeping its mode. Every key and value change leaves alone keeps its
// place and text; only the white space between them is laid out again with a two-space indent. A file that is missing
// (unless created), unreadable or not a JSON object is left alone and ErrUnavailable is returned.
func (f JSONFile) Edit(change func(orderedjson.Object) (orderedjson.Object, bool, error)) error {
	found, err := newSettingsCopy(f)
	if err != nil {
		return err
	}
	content := found.content
	if len(bytes.TrimSpace(content)) == 0 {
		content = []byte("{}")
	}
	object, err := orderedjson.NewObject(content)
	if err != nil {
		return fmt.Errorf("%w: %s is not a JSON object", ErrUnavailable, f.path)
	}
	updated, changed, err := change(object)
	if err != nil || !changed {
		return err
	}
	var laidOut bytes.Buffer
	// Every value was read or built as valid JSON, so the object always indents.
	_ = json.Indent(&laidOut, updated.Encode(), "", indentation)
	laidOut.WriteByte('\n')
	if err := found.BackUp(); err != nil {
		return err
	}
	return found.Replace(laidOut.Bytes())
}

// PutEntry sets the entry key, inside the object under parent when parent is not empty, to value, unless it already
// holds the same JSON value (whatever its layout: a program may rewrite its files with sorted keys).
func (f JSONFile) PutEntry(parent, key string, value []byte) error {
	return f.Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
		holder := config
		if parent != "" {
			held, found := config.Get(parent)
			if !found {
				held = []byte("{}")
			}
			parsed, err := orderedjson.NewObject(held)
			if err != nil {
				return config, false, fmt.Errorf("%w: %s holds a %s it does not understand", ErrUnavailable, f.path, parent)
			}
			holder = parsed
		}
		if raw, found := holder.Get(key); found {
			// The program's own loose JSON, compared as decoded values; it never leaves this method.
			var existing, wanted any
			if json.Unmarshal(raw, &existing) == nil && json.Unmarshal(value, &wanted) == nil && reflect.DeepEqual(existing, wanted) {
				return config, false, nil
			}
		}
		holder = holder.With(key, value)
		if parent == "" {
			return holder, true, nil
		}
		return config.With(parent, holder.Encode()), true, nil
	})
}
