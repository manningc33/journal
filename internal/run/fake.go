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
	// Handler, when set, decides the result of each call, so a test can fail
	// one command and let the others succeed. It replaces the fields below.
	Handler func(Call) ([]byte, error)
	// CaptureOut and CaptureErr are returned from Capture.
	CaptureOut []byte
	CaptureErr error
	// InteractiveErr is returned from Interactive.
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

// LookPath implements Runner. Found binaries resolve to a made-up path.
func (f *Fake) LookPath(name string) (string, error) {
	if f.NotFound[name] {
		return "", &lookupError{name}
	}
	return "/fake/bin/" + name, nil
}

// Find returns the recorded calls to name whose args contain every word in
// sub, in order of invocation. It saves tests from indexing into Args.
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
