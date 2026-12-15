// Ported from Ghostty src/terminal/osc/parsers (change_window_icon, change_window_title, report_pwd, mouse_shape, rxvt_extension, hyperlink, unknown) at commit b1341f00af6736b0da3c204acfdee27f9ab80a67.
// Copyright (c) 2024 Mitchell Hashimoto, Ghostty contributors. MIT License, see
// third_party/ghostty/LICENSE.

package osc

import (
	"strings"
)

// parseWindowTitle parses OSC 0 and 2.
func (p *Parser) parseWindowTitle(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	return ChangeWindowTitle(data)
}

// parseWindowIcon parses OSC 1.
func (p *Parser) parseWindowIcon(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	return ChangeWindowIcon(data)
}

// parsePwd parses OSC 7.
func (p *Parser) parsePwd(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	return ReportPwd{string(data)}
}

// parseMouseShape parses OSC 22.
func (p *Parser) parseMouseShape(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	return MouseShape{string(data)}
}

// parseRxvt parses OSC 777.
func (p *Parser) parseRxvt(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	ext, rest, ok := strings.Cut(string(data), ";")
	if !ok || ext != "notify" {
		return p.invalid()
	}
	title, body, ok := strings.Cut(rest, ";")
	if !ok {
		return p.invalid()
	}
	return ShowDesktopNotification{Title: title, Body: body}
}

// parseHyperlink parses OSC 8.
func (p *Parser) parseHyperlink(byte) Command {
	data, ok := p.terminated()
	if !ok {
		return nil
	}
	options, uri, ok := strings.Cut(string(data), ";")
	if !ok {
		return p.invalid()
	}

	cmd := HyperlinkStart{URI: uri}
	for options != "" {
		// An option is at least one byte, so a leading colon belongs to it.
		end := strings.IndexByte(options[1:], ':') + 1
		if end == 0 {
			end = len(options)
		}
		key, value, ok := strings.Cut(options[:end], "=")
		if !ok {
			break
		}
		if key == "id" && value != "" {
			cmd.ID = value
		}
		if end == len(options) {
			break
		}
		options = options[end+1:]
	}

	if uri == "" {
		if cmd.ID != "" {
			return p.invalid()
		}
		return HyperlinkEnd{}
	}
	return cmd
}

// parseUnknown returns a sequence whose number is not implemented.
func (p *Parser) parseUnknown(terminator byte) Command {
	return Unknown{
		Content:    string(p.buf),
		Truncated:  p.state == stateUnknownTruncated,
		Terminator: terminatorOf(terminator),
	}
}
