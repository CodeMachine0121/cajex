// Package launch holds what every Agent Program proxy does alike with the options a program is started with.
package launch

import "strings"

// Options are the options an Agent Program is started with.
type Options []string

// Without is the options with every occurrence of the named options removed, whether written "name value" or
// "name=value", so an option the proxy sets itself (the model) is given once only.
func (o Options) Without(names ...string) Options {
	kept := make(Options, 0, len(o))
	for index := 0; index < len(o); index++ {
		option := o[index]
		matched := false
		for _, name := range names {
			switch {
			case option == name:
				index++ // the value goes with it
				matched = true
			case strings.HasPrefix(option, name+"="):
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
