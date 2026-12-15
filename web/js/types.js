// The console's wire forms, as JSDoc types: the screen document
// (internal/tuidoc), the sessions list and events (cmd/tuidoc,
// internal/session) and the terminal stream. Go encodes an empty slice as
// null, so a list may be null.

/**
 * A run of a terminal row in one style (internal/termlog).
 * @typedef {{t: string, fg?: string, bg?: string, a?: number}} Span
 * fg and bg are "p<0-255>" (palette) or "#rrggbb"; a holds the bits of A in screen.js.
 */

/** @typedef {{id?: number, e?: number, w?: boolean, s?: Span[] | null}} Row */

/** @typedef {{t: 'text' | 'strong' | 'em' | 'code' | 'link', v: string, href?: string}} Inline */

/**
 * A block of Markdown prose; t says which fields are set: p and h (c, and
 * level for h), ul and ol (items, and start for ol), code (lines), quote
 * (blocks), table (head, rows, align) and hr.
 * @typedef {object} Block
 * @property {'p' | 'h' | 'ul' | 'ol' | 'code' | 'quote' | 'table' | 'hr'} t
 * @property {Inline[] | null} [c]
 * @property {number} [level]
 * @property {(Block[] | null)[] | null} [items]
 * @property {number} [start]
 * @property {(Span[] | null)[] | null} [lines]
 * @property {Block[] | null} [blocks]
 * @property {(Inline[] | null)[] | null} [head]
 * @property {(Inline[] | null)[][] | null} [rows]
 * @property {string[]} [align]
 */

/** @typedef {{n?: number, op: string, text: string}} DiffLine */
/** @typedef {{verb: string, target: string, status?: string}} Step */

/**
 * One thing a turn shows; kind says which fields are set.
 * @typedef {object} Item
 * @property {'text' | 'tool' | 'notice' | 'raw'} kind
 * @property {string} id
 * @property {Block[]} [blocks] text
 * @property {string} [tool] tool: a canonical name (Bash, Read, ...) or the vendor's word
 * @property {string} [verb]
 * @property {string} [target]
 * @property {'ok' | 'error' | 'running'} [status]
 * @property {(Span[] | null)[]} [output]
 * @property {{lines?: number, hint?: string}} [more]
 * @property {DiffLine[]} [diff]
 * @property {Step[]} [steps]
 * @property {'info' | 'warn' | 'error'} [level] notice
 * @property {string} [text]
 * @property {Row[]} [rows] raw
 */

/**
 * @typedef {object} Turn
 * @property {string} id
 * @property {{text: string, collapsed?: string}} [user]
 * @property {Item[]} items
 * @property {{text: string, duration?: string}} [footer]
 * @property {boolean} live
 */

/** @typedef {{product: string, version?: string, model?: string, cwd?: string, notes?: string[]}} Header */
/** @typedef {{status?: string, draft?: string, dialog?: Row[], alt: boolean}} Live */
/** @typedef {{agent: string, header?: Header, turns: Turn[], live: Live | null}} Doc */
/** @typedef {{turns?: Turn[] | null, order?: string[] | null, header?: Header, live: Live | null}} DocUpdate */

/** @typedef {{name: string, bin: string, installed: boolean, notes: string}} Preset */
/** @typedef {{cwd: string, cols: number, rows: number, presets: Preset[]}} Config */

/**
 * A row of GET /api/sessions.
 * @typedef {object} SessionInfo
 * @property {string} session
 * @property {string} title
 * @property {string} preset
 * @property {string} cwd
 * @property {string} created
 * @property {string} updated the last start or input
 * @property {boolean} running
 * @property {boolean} ready the CLI has reported its status at least once
 * @property {'unknown' | 'idle' | 'working' | 'blocked' | 'done' | 'error'} state
 * @property {string} [blocked] permission, question or auth
 * @property {string} [msg]
 * @property {{command_id: string, text: string}[]} pending
 */

/** @typedef {{host: string, seq: number, at: string, kind: string, command_id?: string, phase?: string, notice?: string, message?: string}} SessionEvent */

export {};
