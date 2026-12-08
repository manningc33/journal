package update

import (
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.0", true},
		{"0.2.0", "v0.1.0", true},
		{"v0.2.0", "v0.2.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.1.0", "v0.0.0-SNAPSHOT-de74e6e", true},
		{"v0.2.0", "v0.2.0-rc1", true},
		{"", "v0.1.0", false},
		{"v0.2.0", "dev", false},
	}
	for _, tc := range cases {
		if got := Newer(tc.latest, tc.current); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestStateRoundTrips(t *testing.T) {
	dir := t.TempDir()
	if got := LoadState(dir); got != (State{}) {
		t.Errorf("no state file loaded as %+v", got)
	}
	want := State{Checked: time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC), Latest: "v0.2.0"}
	if err := want.Save(dir); err != nil {
		t.Fatal(err)
	}
	if got := LoadState(dir); !got.Checked.Equal(want.Checked) || got.Latest != want.Latest {
		t.Errorf("loaded %+v, want %+v", got, want)
	}
}
