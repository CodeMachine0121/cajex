package process

import (
	"slices"
	"strings"
)

// EnvironmentWithout is the environment ("NAME=value" each) without the named variable; the given one is left as it is.
func EnvironmentWithout(environment []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(variable string) bool { return strings.HasPrefix(variable, name+"=") })
}
