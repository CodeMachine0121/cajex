package codex

import (
	"bytes"
	"encoding/json"
	"strings"
)

// configOverrides are the arguments that set Codex's configuration for one run, in the order they were set.
type configOverrides []string

// Set adds one: the value is read as TOML.
func (o *configOverrides) Set(key, value string) {
	*o = append(*o, configOption, key+"="+value)
}

// tomlText is a text to put in a configuration value.
type tomlText string

// Quoted is the text as a TOML basic string: JSON's escapes (\" \\ \uXXXX) are TOML's too.
func (t tomlText) Quoted() string {
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	// A string always encodes.
	_ = encoder.Encode(string(t))
	return strings.TrimSpace(encoded.String())
}
