// What the page calls presets, keys, input phases and blocked states.

export const KEYS = [
  {label: 'Enter', seq: '\r', icon: 'enter'},
  {label: 'Esc', seq: '\x1b'},
  {label: '↑', seq: '\x1b[A', aria: 'Up'},
  {label: '↓', seq: '\x1b[B', aria: 'Down'},
];
export const PHASES = {
  queued: ['Queued', 'Waiting until the agent is at rest'],
  typed: ['Typed', 'Typed into the TUI; waiting for the agent to start'],
  started: ['Started', 'The agent started working on it'],
  not_started: ['Not started', 'Typed, but the agent did not start a turn'],
  dropped: ['Paused', 'Released untyped by Stop or an exit; it stays queued and goes before your next message'],
};
export const BLOCKED = {permission: 'Approval', question: 'Question', auth: 'Sign-in'};
// What the page calls each preset; a preset not listed here goes by its name.
const PRESET_LABEL = {
  aider: 'Aider', claude: 'Claude Code', codex: 'Codex', crush: 'Crush', gemini: 'Gemini CLI', goose: 'Goose',
  omp: 'oh-my-pi', 'opencode-v1': 'OpenCode 1.x', 'opencode-v2': 'OpenCode 2.x', pi: 'Pi', qwen: 'Qwen Code',
};
// The presets offered first, when installed.
export const PRESET_ORDER = ['claude', 'codex'];
export const logoText = name => ({claude: 'CC', codex: 'CX'})[name] || name.slice(0, 2).toUpperCase();
export const agentLabel = name => PRESET_LABEL[name] || name;
