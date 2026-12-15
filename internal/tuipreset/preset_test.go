package tuipreset

import (
	"slices"
	"testing"
)

func TestCatalogLookupAndApply(t *testing.T) {
	list := List()
	if len(list) < 11 {
		t.Fatalf("expected at least 11 presets, got %d", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i-1].Name >= list[i].Name {
			t.Fatalf("catalog not sorted: %q >= %q", list[i-1].Name, list[i].Name)
		}
	}

	// Alias lookup
	p, ok := Lookup("claude-code")
	if !ok || p.Name != "claude" || p.ScreenMode != ScreenInline {
		t.Fatalf("Lookup(claude-code) = %+v, %v", p, ok)
	}

	// Apply merges flags and env without clobbering caller overrides or duplicating flags.
	argv, env := p.Apply(
		[]string{"claude", "--model", "opus", "--verbose"},
		[]string{"PATH=/usr/bin", "DISABLE_AUTOUPDATER=0"},
	)
	if !slices.Equal(argv, []string{"claude", "--model", "opus", "--verbose"}) {
		t.Fatalf("unexpected argv: %q", argv)
	}
	if !slices.Contains(env, "CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1") {
		t.Fatalf("missing inline env var: %q", env)
	}
	if !slices.Contains(env, "DISABLE_AUTOUPDATER=0") || slices.Contains(env, "DISABLE_AUTOUPDATER=1") {
		t.Fatalf("caller env override was clobbered: %q", env)
	}

	// Subcommand insertion without duplication.
	oc2, ok := Lookup("opencode-v2")
	if !ok {
		t.Fatal("missing opencode-v2")
	}
	a1, _ := oc2.Apply([]string{"opencode"}, nil)
	if !slices.Equal(a1, []string{"opencode", "mini", "--standalone"}) {
		t.Fatalf("opencode-v2 argv = %q", a1)
	}
	a2, _ := oc2.Apply([]string{"opencode", "mini", "--standalone"}, nil)
	if !slices.Equal(a2, []string{"opencode", "mini", "--standalone"}) {
		t.Fatalf("opencode-v2 duplicated subcommand: %q", a2)
	}

}
