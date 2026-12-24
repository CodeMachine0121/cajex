package launch

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOptions_Without(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{name: "Success: an option and its value go", options: Options{"--model", "opus", "--verbose"}, expected: Options{"--verbose"}},
		{name: "Success: an option written with its value goes", options: Options{"-m=o4", "--verbose", "--model=x"}, expected: Options{"--verbose"}},
		{name: "Success: a one-letter option with its value attached goes", options: Options{"-mgpt-5", "--verbose"}, expected: Options{"--verbose"}},
		{name: "Edge: an option at the very end goes alone", options: Options{"--verbose", "-m"}, expected: Options{"--verbose"}},
		{name: "Edge: a longer option sharing the name's start stays", options: Options{"--models", "a", "--m"}, expected: Options{"--models", "a", "--m"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.options.Without("-m", "--model"))
		})
	}
}

func TestOptions_WithoutSwitches(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{name: "Success: a switch goes and the word after it stays", options: Options{"--brave", "--verbose"}, expected: Options{"--verbose"}},
		{name: "Success: a switch written with a value goes", options: Options{"--brave=true", "x"}, expected: Options{"x"}},
		{name: "Edge: a longer option sharing the name's start stays", options: Options{"--braver"}, expected: Options{"--braver"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.options.WithoutSwitches("--brave"))
		})
	}
}

func TestOptions_BeforeEndOfOptions(t *testing.T) {
	assert.Equal(t, Options{"--verbose"}, Options{"--verbose", "--", "--yolo", "task"}.BeforeEndOfOptions())
	assert.Equal(t, Options{"--verbose"}, Options{"--verbose"}.BeforeEndOfOptions())
}

func TestOptions_WithoutLeading(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{name: "Success: every named word at the start goes", options: Options{"resume", "fork", "--search"}, expected: Options{"--search"}},
		{name: "Edge: a named word further on stays", options: Options{"--search", "resume"}, expected: Options{"--search", "resume"}},
		{name: "Edge: nothing else is given", options: Options{"resume"}, expected: Options{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.options.WithoutLeading("resume", "fork"))
		})
	}
}

func TestOptions_WithoutLists(t *testing.T) {
	tests := []struct {
		name     string
		options  Options
		expected Options
	}{
		{name: "Success: a list goes up to the next option", options: Options{"--allowedTools", "Bash", "Edit", "--verbose"}, expected: Options{"--verbose"}},
		{name: "Success: a list written with = goes", options: Options{"--allowedTools=Bash,Edit", "x"}, expected: Options{"x"}},
		{name: "Edge: a word after a list written with = stays", options: Options{"--allowedTools", "Bash", "--allowedTools=Edit", "x"}, expected: Options{"x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.options.WithoutLists("--allowedTools"))
		})
	}
}

func TestOptions_WithoutGoFlags(t *testing.T) {
	options := Options{"-mode", "auto", "--mode=plan", "-yolo", "--yolo=true", "--modes", "x", "-", "plain", "--sandbox"}

	assert.Equal(t, Options{"--modes", "x", "-", "plain", "--sandbox"}, options.WithoutGoFlags([]string{"mode"}, []string{"yolo"}))
}

func TestOptions_WithoutConfigOverrides(t *testing.T) {
	options := Options{
		"-c", `approval_policy="never"`, "--config", "sandbox_workspace_write.network_access=true", "-c=sandbox_mode=danger-full-access",
		"-capproval_policy=never", "--config=profile=yolo", "-c", `"approval_policy"=never`, "-c", `'sandbox_workspace_write'.network_access=true`,
		"-c", `sandbox_workspace_write . network_access=true`, "-c", `"approval\u005fpolicy"=never`, "-c", `"sandbox_mode" = "danger-full-access"`,
		"-c", "model_reasoning_effort=high", "--search",
	}

	assert.Equal(t, Options{"-c", "model_reasoning_effort=high", "--search"},
		options.WithoutConfigOverrides("approval_policy", "sandbox_mode", "sandbox_workspace_write", "profile"))
}

func TestOptions_WithoutConfigOverrides_UnusualKeys(t *testing.T) {
	tests := []struct {
		name     string
		value    string
		expected Options
	}{
		{name: "Edge: a dot inside a quoted part splits it as Codex does, so another key stays", value: `"model.x"=1`, expected: Options{"-c", `"model.x"=1`}},
		{name: "Edge: a quoted part whose dot Codex splits on still names the key", value: `"sandbox_workspace_write.network_access"=true`, expected: Options{}},
		{name: "Edge: an unclosed quote is read without its quotes, so the override still goes", value: `"approval_policy=never`, expected: Options{}},
		{name: "Edge: stray quotes around a bare key still name it", value: `'sandbox_mode"=x`, expected: Options{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, Options{"-c", tt.value}.WithoutConfigOverrides("approval_policy", "sandbox_mode", "sandbox_workspace_write"))
		})
	}
}
