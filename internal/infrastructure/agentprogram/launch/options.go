// Package launch holds what every Agent Program proxy does alike with the options a program is started with.
package launch

import (
	"slices"
	"strconv"
	"strings"
)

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

// BeforeEndOfOptions is the options up to a bare "--", which would turn every option Cajex adds after them into
// positional text.
func (o Options) BeforeEndOfOptions() Options {
	for index, option := range o {
		if option == "--" {
			return append(Options{}, o[:index]...)
		}
	}
	return append(Options{}, o...)
}

// WithoutLeading is the options without the named words at their start.
func (o Options) WithoutLeading(names ...string) Options {
	first := slices.IndexFunc(o, func(option string) bool { return !slices.Contains(names, option) })
	if first < 0 {
		return Options{}
	}
	return slices.Clone(o[first:])
}

// WithoutLists is the options with every occurrence of the named options that take a list removed, with every word
// of the list up to the next option ("name a b c"), or the list written "name=a,b".
func (o Options) WithoutLists(names ...string) Options {
	kept := make(Options, 0, len(o))
	inList := false
	for _, option := range o {
		if inList && !strings.HasPrefix(option, "-") {
			continue
		}
		inList = slices.Contains(names, option)
		if !inList && !slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(option, name+"=") }) {
			kept = append(kept, option)
		}
	}
	return kept
}

// WithoutGoFlags is the options with the named options removed as a program parsing with Go's flag package reads
// them: one dash or two, "name=value" or, for the options in values, "name value". Names are given without dashes.
func (o Options) WithoutGoFlags(values []string, switches []string) Options {
	kept := make(Options, 0, len(o))
	for index := 0; index < len(o); index++ {
		option := o[index]
		body, flagged := strings.CutPrefix(option, "-")
		body = strings.TrimPrefix(body, "-")
		name, _, written := strings.Cut(body, "=")
		switch {
		case !flagged || option == "-" || option == "--":
			kept = append(kept, option)
		case slices.Contains(values, name):
			if !written {
				index++ // the value goes with it
			}
		case slices.Contains(switches, name):
		default:
			kept = append(kept, option)
		}
	}
	return kept
}

// WithoutConfigOverrides is the options with every configuration override ("-c key=value", "--config key=value",
// "-c=key=value", "-ckey=value") whose key is one of keys, or lies under one of them, removed.
func (o Options) WithoutConfigOverrides(keys ...string) Options {
	overridden := func(value string) bool {
		raw, _, _ := strings.Cut(strings.TrimSpace(value), "=")
		// A key may be written by parts with blanks around the dots, each part quoted or bare, with TOML escapes inside
		// a double-quoted part: compare the parts as TOML reads them.
		parts := strings.Split(raw, ".")
		for index, part := range parts {
			part = strings.TrimSpace(part)
			if unquoted, err := strconv.Unquote(part); err == nil && strings.HasPrefix(part, `"`) {
				part = unquoted
			}
			parts[index] = strings.Trim(part, `"'`)
		}
		key := strings.Join(parts, ".")
		for _, wanted := range keys {
			if key == wanted || strings.HasPrefix(key, wanted+".") {
				return true
			}
		}
		return false
	}
	kept := make(Options, 0, len(o))
	for index := 0; index < len(o); index++ {
		option := o[index]
		switch {
		case (option == "-c" || option == "--config") && index+1 < len(o) && overridden(o[index+1]):
			index++
		case strings.HasPrefix(option, "-c=") && overridden(option[3:]),
			strings.HasPrefix(option, "--config=") && overridden(option[len("--config="):]),
			strings.HasPrefix(option, "-c") && !strings.HasPrefix(option, "-c=") && len(option) > 2 && overridden(option[2:]):
		default:
			kept = append(kept, option)
		}
	}
	return kept
}
