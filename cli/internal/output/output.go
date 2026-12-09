// Package output provides formatting and short-reference parsing helpers for the onepixel CLI.
package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"text/tabwriter"

	"onepixel_backend/common/radix64"
)

// WriteJSON encodes v as 2-space indented JSON to w.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// WriteTable writes headers and rows as aligned columns using text/tabwriter.
func WriteTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if len(headers) > 0 {
		if _, err := fmt.Fprintln(tw, strings.Join(headers, "\t")); err != nil {
			return err
		}
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(tw, strings.Join(row, "\t")); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// MaskSecret formats a sensitive credential for safe display in status/config output.
func MaskSecret(s string) string {
	if s == "" {
		return "not set"
	}
	if len(s) <= 8 {
		return "set (***)"
	}
	return "set (***" + s[len(s)-4:] + ")"
}

// ParseShortRef parses a short code reference ("code", "group/code", or full URL)
// combined with an optional --group flag, validating both against radix64 rules.
func ParseShortRef(raw, flagGroup string) (group, code string, err error) {
	raw = strings.TrimSpace(raw)
	flagGroup = strings.TrimSpace(flagGroup)
	if raw == "" {
		return "", "", errors.New("short reference is required")
	}

	if strings.Contains(raw, "://") {
		u, parseErr := url.Parse(raw)
		if parseErr != nil {
			return "", "", fmt.Errorf("invalid short URL %q: %w", raw, parseErr)
		}
		raw = u.Path
	}

	p := strings.Trim(raw, "/")
	if p == "" {
		return "", "", errors.New("short code is required")
	}

	if strings.Contains(p, "/") {
		parts := strings.Split(p, "/")
		if len(parts) > 2 {
			return "", "", fmt.Errorf("invalid short reference %q: expected <code> or <group>/<code>", raw)
		}
		if parts[0] == "" || parts[1] == "" {
			return "", "", fmt.Errorf("invalid short reference %q: empty group or short code", raw)
		}
		if flagGroup != "" {
			return "", "", fmt.Errorf("ambiguous group: specified both in %q and via --group %q", raw, flagGroup)
		}
		group = parts[0]
		code = parts[1]
	} else {
		group = flagGroup
		code = p
	}

	if !radix64.IsValidShortCode(code) {
		return "", "", fmt.Errorf("invalid short code %q: must be 1-%d radix64 characters", code, radix64.MaxSafeStringLength)
	}
	if group != "" && !radix64.IsValidGroupName(group) {
		return "", "", fmt.Errorf("invalid group name %q: must be 1-%d radix64 characters and not start with '0'", group, radix64.MaxSafeStringLength)
	}
	return group, code, nil
}
