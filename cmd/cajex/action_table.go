package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// anyCount lets an action take any number of positional arguments and check them itself.
const anyCount = -1

// usageError is a call the command does not understand: its text is shown as it is, and the command exits with 2.
type usageError struct{ text string }

func (e usageError) Error() string { return e.text }

// exitStatus ends a command that already told its result with an exit code of its own.
type exitStatus int

func (s exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(s)) }

// actionRun does one action, with the way to the Daemon and the positional arguments of the call.
type actionRun func(session commandSession, positionals []string) error

// commandAction is one action of a command: how many positional arguments it takes, and the flags it declares for the
// run that reads them.
type commandAction struct {
	positionals int
	declare     func(flags *flag.FlagSet) actionRun
}

// actionTable is a command made of named actions, such as "cajex board open".
type actionTable struct {
	commandName string
	usage       string
	unreachable unreachableDaemonVo
	actions     map[string]commandAction
	// unknownActionWord is what the command calls an action when it names an unknown one; without it only the usage is
	// shown.
	unknownActionWord string
	// declareUnknown declares the flags that are read before an unknown action is refused, so that a bad flag is told
	// first; without it an unknown action is refused at once.
	declareUnknown func(flags *flag.FlagSet)
}

// run does the action the arguments name and returns the exit code.
func (t actionTable) run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, t.usage)
		return 2
	}
	name := args[0]
	action, known := t.actions[name]
	unknownAction := t.usage
	if t.unknownActionWord != "" {
		unknownAction = fmt.Sprintf("cajex %s: unknown %s %q\n\n%s", t.commandName, t.unknownActionWord, name, t.usage)
	}
	if !known && t.declareUnknown == nil {
		_, _ = io.WriteString(stderr, unknownAction)
		return 2
	}
	if !known {
		action = commandAction{positionals: anyCount, declare: func(flags *flag.FlagSet) actionRun {
			t.declareUnknown(flags)
			return func(commandSession, []string) error { return usageError{unknownAction} }
		}}
	}

	flags := flag.NewFlagSet("cajex "+t.commandName+" "+name, flag.ContinueOnError)
	chosenHome := flags.String("home", "", homeFlagUsage)
	run := action.declare(flags)
	positionals, err := parseInterspersed(flags, args[1:])
	if err != nil || (action.positionals != anyCount && len(positionals) != action.positionals) {
		_, _ = io.WriteString(stderr, t.usage)
		return 2
	}

	session := newCommandSession(t.commandName, t.unreachable, *chosenHome, stdout, stderr)
	err = run(session, positionals)
	var refusal usageError
	var status exitStatus
	switch {
	case err == nil:
		return 0
	case errors.As(err, &refusal):
		_, _ = io.WriteString(stderr, refusal.text)
		return 2
	case errors.As(err, &status):
		return int(status)
	}
	return session.reportFailure(err)
}

// parseInterspersed parses flags that may sit before or after the positional arguments and returns the positionals.
func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	flags.SetOutput(io.Discard)
	positionals := []string{}
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		if flags.NArg() == 0 {
			return positionals, nil
		}
		positionals = append(positionals, flags.Arg(0))
		args = flags.Args()[1:]
	}
}
