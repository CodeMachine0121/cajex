package main

import "flag"

// renamedFlags are the present names of flags by the names they had before. The old ones still work, so that scripts and
// running agents go on; docs/cli.md lists them.
type renamedFlags map[string]string

// DeclareOn lets the declared flags be given by their old names too: both set the same value, and the later one counts.
// The help shows the present names only.
func (r renamedFlags) DeclareOn(flags *flag.FlagSet) {
	for oldName, name := range r {
		flags.Var(flags.Lookup(name).Value, oldName, "old name of --"+name)
	}
	flags.Usage = func() {
		shown := flag.NewFlagSet(flags.Name(), flag.ContinueOnError)
		shown.SetOutput(flags.Output())
		flags.VisitAll(func(declared *flag.Flag) {
			if _, old := r[declared.Name]; !old {
				shown.Var(declared.Value, declared.Name, declared.Usage)
				shown.Lookup(declared.Name).DefValue = declared.DefValue
			}
		})
		shown.Usage()
	}
}
