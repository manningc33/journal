package editor

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestCommand(t *testing.T) {
	const file = "/x/entry.md"
	cases := []struct {
		name string
		cfg  config.EditorConfig
		env  func(string) string
		want []string
	}{
		{
			name: "defaults match the original script",
			cfg:  config.Defaults().Editor,
			env:  env(),
			want: []string{"nvim", "+3", file},
		},
		{
			name: "config cmd wins over the environment",
			cfg:  config.EditorConfig{Cmd: "vim", Line: 3},
			env:  env("VISUAL", "code", "EDITOR", "nano"),
			want: []string{"vim", "+3", file},
		},
		{
			name: "VISUAL wins over EDITOR",
			cfg:  config.EditorConfig{Line: 3},
			env:  env("VISUAL", "nano", "EDITOR", "vim"),
			want: []string{"nano", "+3", file},
		},
		{
			name: "EDITOR is used when VISUAL is blank",
			cfg:  config.EditorConfig{Line: 5},
			env:  env("VISUAL", "  ", "EDITOR", "hx"),
			want: []string{"hx", "+5", file},
		},
		{
			name: "an editor not known to take +N gets just the file",
			cfg:  config.EditorConfig{Line: 3},
			env:  env("EDITOR", "code --wait"),
			want: []string{"code", "--wait", file},
		},
		{
			name: "environment arguments come before the line",
			cfg:  config.EditorConfig{Line: 3},
			env:  env("VISUAL", "emacsclient -t"),
			want: []string{"emacsclient", "-t", "+3", file},
		},
		{
			name: "the editor is matched by base name",
			cfg:  config.EditorConfig{Cmd: "/usr/local/bin/NVIM.exe", Line: 3},
			env:  env(),
			want: []string{"/usr/local/bin/NVIM.exe", "+3", file},
		},
		{
			name: "a windows path is matched by base name",
			cfg:  config.EditorConfig{Cmd: `C:\tools\vim.exe`, Line: 3},
			env:  env(),
			want: []string{`C:\tools\vim.exe`, "+3", file},
		},
		{
			name: "explicit args are used as written",
			cfg:  config.EditorConfig{Cmd: "code", Args: []string{"-g", "{file}:{line}"}, Line: 3},
			env:  env(),
			want: []string{"code", "-g", file + ":3"},
		},
		{
			name: "explicit args apply to an environment editor too",
			cfg:  config.EditorConfig{Args: []string{"--line={line}"}, Line: 7},
			env:  env("EDITOR", "myed -x"),
			want: []string{"myed", "-x", "--line=7", file},
		},
		{
			name: "explicit empty args turn the default off",
			cfg:  config.EditorConfig{Cmd: "nvim", Args: []string{}, Line: 3},
			env:  env(),
			want: []string{"nvim", file},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, args, err := Command(tc.cfg, tc.env, file)
			if err != nil {
				t.Fatal(err)
			}
			if got := append([]string{name}, args...); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCommandBadEnvironment(t *testing.T) {
	_, _, err := Command(config.EditorConfig{Line: 3}, env("EDITOR", `vim "oops`), "/x/entry.md")
	if err == nil || !strings.Contains(err.Error(), "$EDITOR") {
		t.Errorf("err = %v, want one naming $EDITOR", err)
	}
}

func TestOpenRunsInteractively(t *testing.T) {
	fake := &run.Fake{}
	if err := Open(context.Background(), fake, config.Defaults().Editor, env(), "/x/entry.md"); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 1 {
		t.Fatalf("calls = %d", len(fake.Calls))
	}
	c := fake.Calls[0]
	if c.Kind != "interactive" || c.Name != "nvim" || !reflect.DeepEqual(c.Args, []string{"+3", "/x/entry.md"}) {
		t.Errorf("call = %+v", c)
	}

	if err := Open(context.Background(), fake, config.EditorConfig{Line: 3}, env("VISUAL", "'"), "/x/entry.md"); err == nil {
		t.Error("expected an error for an unparsable $VISUAL")
	}
	if len(fake.Calls) != 1 {
		t.Errorf("editor launched despite the error: %v", fake.Calls)
	}
}

func TestSplit(t *testing.T) {
	cases := []struct {
		in        string
		backslash bool
		want      []string
	}{
		{"", true, nil},
		{"   ", true, nil},
		{"vim", true, []string{"vim"}},
		{"  code   --wait\t-n ", true, []string{"code", "--wait", "-n"}},
		{`"/opt/my editor/bin/ed" -x`, true, []string{"/opt/my editor/bin/ed", "-x"}},
		{`'/opt/my editor/ed' 'a "b"'`, true, []string{"/opt/my editor/ed", `a "b"`}},
		{`/opt/my\ editor/ed`, true, []string{"/opt/my editor/ed"}},
		{`ed "say \"hi\""`, true, []string{"ed", `say "hi"`}},
		{`ed ''`, true, []string{"ed", ""}},
		{`ed a"b c"d`, true, []string{"ed", "ab cd"}},
		{`C:\tools\vim.exe -n`, false, []string{`C:\tools\vim.exe`, "-n"}},
		{`"C:\Program Files\vim\vim.exe" -n`, false, []string{`C:\Program Files\vim\vim.exe`, "-n"}},
	}
	for _, tc := range cases {
		got, err := split(tc.in, tc.backslash)
		if err != nil {
			t.Errorf("split(%q): %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("split(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{`vim "x`, `vim 'x`, `vim \`} {
		if _, err := split(in, true); err == nil {
			t.Errorf("split(%q): expected an error", in)
		}
	}
}

func TestResolveSource(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	cases := []struct {
		name       string
		cfg        config.EditorConfig
		env        map[string]string
		wantName   string
		wantSource string
		wantArgs   []string
	}{
		{"config wins", config.EditorConfig{Cmd: "hx"}, map[string]string{"VISUAL": "vi", "EDITOR": "nano"}, "hx", SourceConfig, nil},
		{"visual", config.EditorConfig{}, map[string]string{"VISUAL": "code --wait", "EDITOR": "nano"}, "code", SourceVisual, []string{"--wait"}},
		{"editor", config.EditorConfig{}, map[string]string{"VISUAL": "  ", "EDITOR": "nano"}, "nano", SourceEditor, []string{}},
		{"fallback", config.EditorConfig{}, nil, Fallback, SourceFallback, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, source, args, err := Resolve(tc.cfg, env(tc.env))
			if err != nil {
				t.Fatal(err)
			}
			if name != tc.wantName || source != tc.wantSource || !slices.Equal(args, tc.wantArgs) {
				t.Errorf("Resolve = %q, %q, %v; want %q, %q, %v", name, source, args, tc.wantName, tc.wantSource, tc.wantArgs)
			}
		})
	}
}

// A file that is not an entry opens with no cursor line.
func TestPlainCommand(t *testing.T) {
	noEnv := func(string) string { return "" }
	cases := []struct {
		name string
		cfg  config.EditorConfig
		env  func(string) string
		want []string
	}{
		{"default editor gets no +N", config.EditorConfig{Line: 3}, noEnv, []string{"nvim", "msg.txt"}},
		{"explicit args keep their flags", config.EditorConfig{Cmd: "code", Args: []string{"--wait", "--goto", "{file}:{line}"}, Line: 3}, noEnv, []string{"code", "--wait", "--goto", "msg.txt:1"}},
		{"explicit +{line} becomes +1", config.EditorConfig{Cmd: "vim", Args: []string{"+{line}"}, Line: 9}, noEnv, []string{"vim", "+1", "msg.txt"}},
		{"empty args", config.EditorConfig{Cmd: "vim", Args: []string{}, Line: 3}, noEnv, []string{"vim", "msg.txt"}},
		{"env args are kept", config.EditorConfig{Line: 3}, func(k string) string {
			if k == "EDITOR" {
				return "emacsclient -t"
			}
			return ""
		}, []string{"emacsclient", "-t", "msg.txt"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, args, err := PlainCommand(tc.cfg, tc.env, "msg.txt")
			if err != nil {
				t.Fatal(err)
			}
			if got := append([]string{name}, args...); !slices.Equal(got, tc.want) {
				t.Errorf("PlainCommand = %v, want %v", got, tc.want)
			}
		})
	}
	if _, _, err := PlainCommand(config.EditorConfig{}, func(string) string { return `vi "x` }, "f"); err == nil {
		t.Error("expected an error for an unparsable $VISUAL")
	}

	fake := &run.Fake{}
	if err := OpenPlain(context.Background(), fake, config.EditorConfig{Line: 3}, noEnv, "msg.txt"); err != nil {
		t.Fatal(err)
	}
	if c := fake.Calls[0]; c.Kind != "interactive" || c.Name != "nvim" || !slices.Equal(c.Args, []string{"msg.txt"}) {
		t.Errorf("OpenPlain ran %v", c)
	}
	if err := OpenPlain(context.Background(), fake, config.EditorConfig{}, func(string) string { return `vi "x` }, "f"); err == nil {
		t.Error("expected OpenPlain to report an unparsable $VISUAL")
	}
}
