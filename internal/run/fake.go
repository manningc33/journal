package run

import "context"

type Call struct {
	Kind string // "interactive" or "capture"
	Name string
	Args []string
}

// Fake is a Runner that records calls instead of executing them.
type Fake struct {
	Calls []Call

	NotFound map[string]bool
	// Handler, when set, decides each call's result and replaces the fields below.
	Handler        func(Call) ([]byte, error)
	CaptureOut     []byte
	CaptureErr     error
	InteractiveErr error
}

func (f *Fake) Interactive(_ context.Context, name string, args ...string) error {
	c := Call{Kind: "interactive", Name: name, Args: args}
	f.Calls = append(f.Calls, c)
	if f.Handler != nil {
		_, err := f.Handler(c)
		return err
	}
	return f.InteractiveErr
}

func (f *Fake) Capture(_ context.Context, name string, args ...string) ([]byte, error) {
	c := Call{Kind: "capture", Name: name, Args: args}
	f.Calls = append(f.Calls, c)
	if f.Handler != nil {
		return f.Handler(c)
	}
	return f.CaptureOut, f.CaptureErr
}

// Found binaries resolve to a made-up path.
func (f *Fake) LookPath(name string) (string, error) {
	if f.NotFound[name] {
		return "", &lookupError{name}
	}
	return "/fake/bin/" + name, nil
}

// Find returns the calls to name whose args contain every word in sub.
func (f *Fake) Find(name string, sub ...string) []Call {
	var out []Call
	for _, c := range f.Calls {
		if c.Name == name && containsAll(c.Args, sub) {
			out = append(out, c)
		}
	}
	return out
}

func containsAll(args, sub []string) bool {
	for _, want := range sub {
		found := false
		for _, a := range args {
			if a == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

type lookupError struct{ name string }

func (e *lookupError) Error() string { return "executable not found: " + e.name }
