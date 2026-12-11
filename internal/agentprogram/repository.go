package agentprogram

// IExecutableLocatorProxy finds programs the way the Daemon would start them.
type IExecutableLocatorProxy interface {
	// Find returns the absolute place of the first executable called name on the Daemon's PATH; shell aliases and
	// functions are invisible to it.
	Find(name string) (string, error)
	// Check returns an error unless place is an executable file.
	Check(place string) error
}
