// Package orderedjson edits a JSON object the way a person would: its members keep their order and every key and value
// keeps its exact text as read (white space between members is not kept), so changing one member leaves the rest of
// the document as it was.
package orderedjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
)

// ErrNotAnObject means the text is not one JSON object.
var ErrNotAnObject = errors.New("not a JSON object")

type member struct {
	key string
	// rawKey is the key's text as read, quotes and escapes included.
	rawKey json.RawMessage
	value  json.RawMessage
}

// Object is a JSON object as an ordered list of members; a repeated key is kept as written. It never changes: With
// returns a new Object.
type Object struct {
	members []member
}

// NewObject reads one JSON object, with nothing but white space after it; its keys and values are kept as their exact
// text.
func NewObject(raw []byte) (Object, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return Object{}, ErrNotAnObject
	}
	members := []member{}
	for decoder.More() {
		// The key's text runs from after the previous member (its comma and white space trimmed) to the key's end.
		start := decoder.InputOffset()
		token, err := decoder.Token()
		if err != nil {
			return Object{}, ErrNotAnObject
		}
		rawKey := bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(raw[start:decoder.InputOffset()]), []byte(",")))
		// Inside an object a token that is not the closing brace is always a key.
		key, _ := token.(string)
		var value json.RawMessage // decode target
		if err := decoder.Decode(&value); err != nil {
			return Object{}, ErrNotAnObject
		}
		members = append(members, member{key: key, rawKey: slices.Clone(rawKey), value: value})
	}
	if _, err := decoder.Token(); err != nil {
		return Object{}, ErrNotAnObject
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Object{}, ErrNotAnObject
	}
	return Object{members: members}, nil
}

// Get is the text of the member's value; with a repeated key, the last one, as a JSON reader takes it.
func (o Object) Get(key string) (json.RawMessage, bool) {
	index := o.lastIndex(key)
	if index < 0 {
		return nil, false
	}
	return o.members[index].value, true
}

// HasTrue says whether the member's value is the JSON value true.
func (o Object) HasTrue(key string) bool {
	value, found := o.Get(key)
	accepted := false
	return found && json.Unmarshal(value, &accepted) == nil && accepted
}

// With is the object with the member's value replaced in its place (the last one, for a repeated key), or added at the
// end when there is none; a new key is written without escaping "<", ">" or "&".
func (o Object) With(key string, value json.RawMessage) Object {
	members := slices.Clone(o.members)
	if index := o.lastIndex(key); index >= 0 {
		members[index].value = value
		return Object{members: members}
	}
	var rawKey bytes.Buffer
	encoder := json.NewEncoder(&rawKey)
	encoder.SetEscapeHTML(false)
	// A string always encodes; the encoder ends it with a line break.
	_ = encoder.Encode(key)
	return Object{members: append(members, member{key: key, rawKey: bytes.TrimSuffix(rawKey.Bytes(), []byte("\n")), value: value})}
}

// Encode writes the object in its order with every key's and value's own text, members separated by commas only.
func (o Object) Encode() json.RawMessage {
	var text bytes.Buffer
	text.WriteByte('{')
	for index, each := range o.members {
		if index > 0 {
			text.WriteByte(',')
		}
		text.Write(each.rawKey)
		text.WriteByte(':')
		text.Write(each.value)
	}
	text.WriteByte('}')
	return text.Bytes()
}

// lastIndex is the place of the last member with the key, or -1.
func (o Object) lastIndex(key string) int {
	for index := len(o.members) - 1; index >= 0; index-- {
		if o.members[index].key == key {
			return index
		}
	}
	return -1
}
