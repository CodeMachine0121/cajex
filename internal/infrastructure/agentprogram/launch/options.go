// Package launch holds what every Agent Program proxy does alike with the options a program is started with.
package launch

import "strings"

// Options are the options an Agent Program is started with.
type Options []string

// Without is the options with every occurrence of the named options that take a value removed, with their value:
// "name value", "name=value" and, for a one-letter option, "-nvalue". An option the proxy sets itself (the model, the
// level) is so given once only.
func (o Options) Without(names ...string) Options {
	kept := make(Options, 0, len(o))
	for index := 0; index < len(o); index++ {
		option, matched := o[index], false
		for _, name := range names {
			attached := len(name) == 2 && name[0] == '-' && name[1] != '-' && strings.HasPrefix(option, name) && len(option) > 2
			switch {
			case option == name:
				index++ // the value goes with it
				matched = true
			case strings.HasPrefix(option, name+"="), attached:
				matched = true
			}
			if matched {
				break
			}
		}
		if !matched {
			kept = append(kept, option)
		}
	}
	return kept
}

// WithoutSwitches is the options with every occurrence of the named switches (options that take no value) removed,
// alone or written "name=value"; the word after a switch is kept.
func (o Options) WithoutSwitches(names ...string) Options {
	kept := make(Options, 0, len(o))
	for _, option := range o {
		matched := false
		for _, name := range names {
			if option == name || strings.HasPrefix(option, name+"=") {
				matched = true
				break
			}
		}
		if !matched {
			kept = append(kept, option)
		}
	}
	return kept
}
