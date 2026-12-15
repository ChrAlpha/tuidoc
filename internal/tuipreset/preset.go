// Package tuipreset provides declarative, standard user-facing TUI
// presentation presets for coding agent CLIs.
//
// Each preset configures a CLI into its cleanest, most linear, highest-signal
// terminal presentation mode (inline primary scrollback over fullscreen
// alternate screen, visible tool details, distinct user-turn contrast, and
// suppressed update/telemetry/animation noise) using only documented CLI
// flags, environment variables and user settings, never vendor protocols,
// hooks or transcript sidecars. A launch applies the flags and variables; the
// settings files (ConfigFiles) are listed for a person to apply by hand.
//
// Keeping launch normalization here lets internal/tuidoc remain 100% blind and
// vendor-agnostic while maximizing end-to-end de-rendering stability across
// real coding agents.
package tuipreset

import (
	"slices"
	"strings"
)

// ScreenMode records the terminal screen buffer mode a preset targets.
type ScreenMode string

const (
	ScreenInline    ScreenMode = "inline"
	ScreenAltScreen ScreenMode = "alt-screen"
)

// Axes summarizes which presentation axes a preset normalizes.
type Axes struct {
	Inline          bool `json:"inline"`
	ToolDetail      bool `json:"tool_detail"`
	UserContrast    bool `json:"user_contrast"`
	NoiseSuppressed bool `json:"noise_suppressed"`
}

// ConfigFile is a settings file, relative to the CLI's own config directory,
// that completes a preset. Nothing writes it: a launch never touches the
// user's configuration.
type ConfigFile struct {
	RelPath string `json:"rel_path"`
	Content string `json:"content"`
}

// Preset describes the standard presentation knobs for one coding agent CLI.
type Preset struct {
	Name        string            `json:"name"`
	Bin         string            `json:"bin"` // the executable, found on PATH
	Aliases     []string          `json:"aliases,omitempty"`
	ScreenMode  ScreenMode        `json:"screen_mode"`
	Subcommand  []string          `json:"subcommand,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	ConfigFiles []ConfigFile      `json:"config_files,omitempty"`
	Axes        Axes              `json:"axes"`
	Notes       string            `json:"notes,omitempty"`
}

// catalog holds all empirically verified TUI presentation presets, sorted by Name.
var catalog = []Preset{
	{
		Name:       "aider",
		Bin:        "aider",
		ScreenMode: ScreenInline,
		Args:       []string{"--no-check-update", "--no-show-model-warnings", "--no-show-release-notes", "--no-analytics"},
		Axes:       Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes:      "Inline prompt_toolkit TUI with green '>' prompt and Markdown output; suppresses update, release-note, analytics, and model-warning banners.",
	},
	{
		Name:       "claude",
		Bin:        "claude",
		Aliases:    []string{"claude-code"},
		ScreenMode: ScreenInline,
		Args:       []string{"--verbose"},
		Env: map[string]string{
			"CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN":     "1",
			"DISABLE_AUTOUPDATER":                      "1",
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
			"CLAUDE_CODE_DISABLE_BACKGROUND_TASKS":     "1",
		},
		Axes:  Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "Forces primary scrollback (alt=false) and expands Bash/tool commands and outputs via --verbose.",
	},
	{
		Name:       "codex",
		Bin:        "codex",
		ScreenMode: ScreenInline,
		Args: []string{
			"-c", `tui.alternate_screen="never"`,
			"-c", "check_for_update_on_startup=false",
		},
		Axes:  Axes{Inline: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "Forces primary scrollback (alt=false) and disables startup update check.",
	},
	{
		Name:       "crush",
		Bin:        "crush",
		ScreenMode: ScreenAltScreen,
		Axes:       Axes{UserContrast: true},
		Notes:      "Fullscreen Bubbletea alt-screen TUI with right sidebar; handled natively by tuidoc Viewport. Config supports disable_provider_auto_update and disable_metrics.",
	},
	{
		Name:       "gemini",
		Bin:        "gemini",
		Aliases:    []string{"gemini-cli"},
		ScreenMode: ScreenInline,
		Axes:       Axes{Inline: true, UserContrast: true},
		Notes:      "Native inline Ink TUI (alt=false, confirmed with ui.useAlternateBuffer: false in settings).",
	},
	{
		Name:       "goose",
		Bin:        "goose",
		ScreenMode: ScreenInline,
		Subcommand: []string{"session"},
		Env: map[string]string{
			"GOOSE_TELEMETRY_ENABLED": "false",
		},
		Axes:  Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "Inline session mode with telemetry off; omits --debug to avoid raw TextContent struct noise.",
	},
	{
		Name:       "omp",
		Bin:        "omp",
		Aliases:    []string{"oh-my-pi"},
		ScreenMode: ScreenInline,
		Args:       []string{"--motion=none", "--spinner-interval=0", "--no-title"},
		ConfigFiles: []ConfigFile{
			{
				RelPath: "config.yml",
				Content: "startup:\n  quiet: true\n  checkUpdate: false\n  setupWizard: false\ntui:\n  completeScrollback: true\n",
			},
		},
		Axes:  Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "Inline mode with static motion/spinner, complete scrollback, and suppressed update/wizard noise.",
	},
	{
		Name:       "opencode-v1",
		Bin:        "opencode",
		ScreenMode: ScreenInline,
		Args:       []string{"--mini"},
		Env: map[string]string{
			"OPENCODE_DISABLE_MODELS_FETCH": "1",
		},
		Axes:  Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "OpenCode 1.x native inline mini mode (alt=false): avoids full-screen #0a0a0a canvas and sidebar while showing shell commands and outputs. Unstyled single-line code snippets in mini mode share plain prose formatting and degrade best-effort to paragraphs.",
	},
	{
		Name:       "opencode-v2",
		Bin:        "opencode",
		ScreenMode: ScreenInline,
		Subcommand: []string{"mini", "--standalone"},
		Axes:       Axes{Inline: true, UserContrast: true, NoiseSuppressed: true},
		Notes:      "OpenCode 2.x native inline mini mode (alt=false); note that v2 mini may omit completed tool details on the final screen compared to fullscreen alt-screen, and unstyled single-line code snippets degrade best-effort to paragraphs.",
	},
	{
		Name:       "pi",
		Bin:        "pi",
		ScreenMode: ScreenInline,
		Args:       []string{"--tui-mode", "regular", "--use-theme", "dark", "--offline"},
		ConfigFiles: []ConfigFile{
			{
				RelPath: "settings.json",
				Content: "{\"quietStartup\":true,\"tuiMode\":\"regular\"}\n",
			},
		},
		Axes:  Axes{Inline: true, ToolDetail: true, UserContrast: true, NoiseSuppressed: true},
		Notes: "Forces inline scrollback and high-contrast dark theme (distinct shaded user band #213b49), making user turns statically distinguishable without relying solely on PTY input epochs.",
	},
	{
		Name:       "qwen",
		Bin:        "qwen",
		Aliases:    []string{"qwen-code"},
		ScreenMode: ScreenAltScreen,
		Args:       []string{"--bare"},
		Axes:       Axes{UserContrast: true},
		Notes:      "Ink alt-screen TUI with --bare reducing workspace auto-discovery (auto-update banners may still appear); handled natively by tuidoc Viewport. Passing --screen-reader forces inline output at the cost of flattening tool cards and syntax blocks.",
	},
}

// List returns a copy of all registered presets sorted by name.
func List() []Preset {
	out := make([]Preset, len(catalog))
	copy(out, catalog)
	return out
}

// Lookup finds a preset by exact name or alias (case-insensitive).
func Lookup(name string) (Preset, bool) {
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return Preset{}, false
	}
	for _, p := range catalog {
		if p.Name == want {
			return p, true
		}
		for _, a := range p.Aliases {
			if a == want {
				return p, true
			}
		}
	}
	return Preset{}, false
}

// Apply merges p's Subcommand, Args, and Env into a launch invocation.
//
// For argv: argv[0] is kept first; Subcommand tokens are inserted right after
// argv[0] unless already present at argv[1]; Args are appended when not already
// present in argv.
//
// For env: preset variables are added unless the caller already defined the
// same key in env (so explicit caller overrides always win).
func (p Preset) Apply(argv, env []string) (outArgv, outEnv []string) {
	if len(argv) > 0 {
		outArgv = append(outArgv, argv[0])
		rest := argv[1:]
		if len(p.Subcommand) > 0 && (len(rest) == 0 || rest[0] != p.Subcommand[0]) {
			outArgv = append(outArgv, p.Subcommand...)
		}
		outArgv = append(outArgv, rest...)
		for i := 0; i < len(p.Args); i++ {
			flag := p.Args[i]
			// Keep "-c key=val" or "--flag val" pairs together when checking duplicates.
			if strings.HasPrefix(flag, "-") && !strings.Contains(flag, "=") && i+1 < len(p.Args) && !strings.HasPrefix(p.Args[i+1], "-") {
				val := p.Args[i+1]
				if !hasArgPair(outArgv[1:], flag, val) {
					outArgv = append(outArgv, flag, val)
				}
				i++
				continue
			}
			if !slices.Contains(outArgv[1:], flag) {
				outArgv = append(outArgv, flag)
			}
		}
	}

	outEnv = append([]string(nil), env...)
	existing := make(map[string]bool, len(env))
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); ok {
			existing[k] = true
		}
	}
	keys := make([]string, 0, len(p.Env))
	for k := range p.Env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if !existing[k] {
			outEnv = append(outEnv, k+"="+p.Env[k])
		}
	}
	return outArgv, outEnv
}

func hasArgPair(args []string, flag, val string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == val {
			return true
		}
	}
	return false
}
