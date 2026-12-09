package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	err := WriteJSON(&buf, map[string]any{"code": "abc123", "hits": 5})
	require.NoError(t, err)

	want := "{\n  \"code\": \"abc123\",\n  \"hits\": 5\n}\n"
	assert.Equal(t, want, buf.String())
}

func TestWriteTable(t *testing.T) {
	var buf bytes.Buffer
	headers := []string{"SHORT", "LONG_URL", "HITS"}
	rows := [][]string{
		{"abc", "https://example.com", "10"},
		{"teamA/xyz123", "https://onepixel.link", "200"},
	}

	require.NoError(t, WriteTable(&buf, headers, rows))

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	require.Len(t, lines, 3)
	assert.Contains(t, lines[0], "SHORT")
	assert.Contains(t, lines[0], "LONG_URL")
	assert.Contains(t, lines[0], "HITS")
	// Columns should align vertically: HITS column starts at the same index on all lines.
	assert.Equal(t, strings.Index(lines[0], "HITS"), strings.Index(lines[1], "10"))
	assert.Equal(t, strings.Index(lines[0], "HITS"), strings.Index(lines[2], "200"))
}

func TestMaskSecret(t *testing.T) {
	assert.Equal(t, "not set", MaskSecret(""))
	assert.Equal(t, "set (***)", MaskSecret("short"))
	assert.Equal(t, "set (***)", MaskSecret("12345678"))
	assert.Equal(t, "set (***9012)", MaskSecret("123456789012"))
}

func TestParseShortRef(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		flagGroup string
		wantGroup string
		wantCode  string
		wantErr   string
	}{
		{
			name:     "bare shortcode",
			raw:      "nhg145",
			wantCode: "nhg145",
		},
		{
			name:      "bare shortcode with flagGroup",
			raw:       "nhg145",
			flagGroup: "teamA",
			wantGroup: "teamA",
			wantCode:  "nhg145",
		},
		{
			name:      "group slash code",
			raw:       "teamA/nhg145",
			wantGroup: "teamA",
			wantCode:  "nhg145",
		},
		{
			name:     "full short URL without group",
			raw:      "https://1px.li/nhg145",
			wantCode: "nhg145",
		},
		{
			name:      "full short URL with group and trailing slash",
			raw:       "  https://1px.li/teamA/nhg145/  ",
			wantGroup: "teamA",
			wantCode:  "nhg145",
		},
		{
			name:      "leading and trailing slashes",
			raw:       "/teamA/nhg145/",
			wantGroup: "teamA",
			wantCode:  "nhg145",
		},
		{
			name:      "ambiguous group between ref and flag",
			raw:       "teamA/nhg145",
			flagGroup: "teamB",
			wantErr:   "ambiguous group",
		},
		{
			name:      "ambiguous even when matching group in ref and flag",
			raw:       "https://1px.li/teamA/nhg145",
			flagGroup: "teamA",
			wantErr:   "ambiguous group",
		},
		{
			name:    "empty reference",
			raw:     "   ",
			wantErr: "short reference is required",
		},
		{
			name:    "URL with empty path",
			raw:     "https://1px.li/",
			wantErr: "short code is required",
		},
		{
			name:    "too many segments",
			raw:     "a/b/c",
			wantErr: "expected <code> or <group>/<code>",
		},
		{
			name:    "empty intermediate segment",
			raw:     "teamA//nhg145",
			wantErr: "expected <code> or <group>/<code>",
		},
		{
			name:    "invalid shortcode characters",
			raw:     "bad!code",
			wantErr: "invalid short code",
		},
		{
			name:    "shortcode too long",
			raw:     "12345678901",
			wantErr: "invalid short code",
		},
		{
			name:    "invalid group starting with 0",
			raw:     "0team/nhg145",
			wantErr: "invalid group name",
		},
		{
			name:      "invalid flag group characters",
			raw:       "nhg145",
			flagGroup: "bad.group",
			wantErr:   "invalid group name",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			group, code, err := ParseShortRef(tc.raw, tc.flagGroup)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantGroup, group)
			assert.Equal(t, tc.wantCode, code)
		})
	}
}
