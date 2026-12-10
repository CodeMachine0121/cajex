package orderedjson

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewObject(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		expectedError bool
	}{
		{name: "an object", raw: ` {"a": 1} `},
		{name: "an empty object", raw: `{}`},
		{name: "an array is not an object", raw: `[1]`, expectedError: true},
		{name: "null is not an object", raw: `null`, expectedError: true},
		{name: "nothing is not an object", raw: ``, expectedError: true},
		{name: "a broken object", raw: `{"a": }`, expectedError: true},
		{name: "a key without a value", raw: `{"a"`, expectedError: true},
		{name: "an object that never closes", raw: `{"a": 1`, expectedError: true},
		{name: "an object that ends after a whole member", raw: `{"a": "x"`, expectedError: true},
		{name: "an object closed by the wrong bracket", raw: `{"a": 1]`, expectedError: true},
		{name: "text after the object", raw: `{} 1`, expectedError: true},
		{name: "a word after the object", raw: `{"a":1} xyz`, expectedError: true},
		{name: "a second closing brace", raw: `{"a":1}}`, expectedError: true},
		{name: "white space after the object", raw: "{\"a\":1}\n\t "},
		{name: "a member that is not a key", raw: `{1: 2}`, expectedError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewObject([]byte(tt.raw))

			if tt.expectedError {
				assert.ErrorIs(t, err, ErrNotAnObject)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestObject(t *testing.T) {
	object, err := NewObject([]byte(`{"b": "a<b&c",  "a": [1,  2], "flag": true, "off": false, "b": {"x": null}}`))
	require.NoError(t, err)

	t.Run("a value is read as its own text; a repeated key gives the last one", func(t *testing.T) {
		list, found := object.Get("a")
		repeated, repeatedFound := object.Get("b")
		_, missing := object.Get("zzz")

		assert.True(t, found)
		assert.Equal(t, json.RawMessage(`[1,  2]`), list)
		assert.True(t, repeatedFound)
		assert.Equal(t, json.RawMessage(`{"x": null}`), repeated)
		assert.False(t, missing)
	})
	t.Run("only the value true is true", func(t *testing.T) {
		assert.True(t, object.HasTrue("flag"))
		assert.False(t, object.HasTrue("off"))
		assert.False(t, object.HasTrue("a"))
		assert.False(t, object.HasTrue("zzz"))
	})
	t.Run("encoding keeps order, repeated keys and every character", func(t *testing.T) {
		assert.Equal(t, `{"b":"a<b&c","a":[1,  2],"flag":true,"off":false,"b":{"x": null}}`, string(object.Encode()))
	})
	t.Run("a changed value stays in its place; a new one goes last; the original never changes", func(t *testing.T) {
		changed := object.With("b", json.RawMessage(`1`)).With("new<key>", json.RawMessage(`"v"`))

		assert.Equal(t, `{"b":"a<b&c","a":[1,  2],"flag":true,"off":false,"b":1,"new<key>":"v"}`, string(changed.Encode()))
		assert.Equal(t, `{"b":"a<b&c","a":[1,  2],"flag":true,"off":false,"b":{"x": null}}`, string(object.Encode()))
	})
	t.Run("keys keep their own text, escapes included", func(t *testing.T) {
		escaped, err := NewObject([]byte(`{ "caf\u00e9" : 1 ,"\u003cb\u003e":2}`))
		require.NoError(t, err)

		value, found := escaped.Get("café")

		assert.True(t, found)
		assert.Equal(t, json.RawMessage(`1`), value)
		assert.Equal(t, `{"caf\u00e9":1,"\u003cb\u003e":2}`, string(escaped.Encode()))
		assert.Equal(t, `{"caf\u00e9":3,"\u003cb\u003e":2}`, string(escaped.With("café", json.RawMessage(`3`)).Encode()))
	})
	t.Run("an empty object encodes as one", func(t *testing.T) {
		assert.Equal(t, `{}`, string(Object{}.Encode()))
	})
}
