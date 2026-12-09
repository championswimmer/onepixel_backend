// Package cmd implements the Cobra commands and CLI execution context for onepixel.
package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"onepixel_backend/cli/internal/api"
	"onepixel_backend/cli/internal/config"
	"onepixel_backend/cli/internal/output"
)

// AppContext holds global flags, I/O streams, and binary metadata shared across commands.
type AppContext struct {
	BinName    string
	FlagAPIURL string
	FlagToken  string
	FlagAPIKey string
	FlagConfig string
	JSON       bool
	Quiet      bool
	In         io.Reader
	Out        io.Writer
	Err        io.Writer
}

// detectBinaryName returns "1px" if arg0 invokes the 1px shortcut binary, otherwise "onepixel".
func detectBinaryName(arg0 string) string {
	// Normalize backslashes so Windows paths are parsed consistently across platforms.
	normalized := strings.ReplaceAll(strings.TrimSpace(arg0), "\\", "/")
	base := filepath.Base(normalized)
	if len(base) >= 4 && strings.EqualFold(base[len(base)-4:], ".exe") {
		base = base[:len(base)-4]
	}
	if strings.EqualFold(base, "1px") {
		return "1px"
	}
	return "onepixel"
}

// Execute builds the root command from arg0, runs it with the provided streams and args, and returns any error.
func Execute(arg0 string, args []string, in io.Reader, out, errOut io.Writer) error {
	ctx := &AppContext{
		BinName: detectBinaryName(arg0),
		In:      in,
		Out:     out,
		Err:     errOut,
	}
	rootCmd := NewRootCmd(ctx)
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

// NewRootCmd constructs the root Cobra command with all persistent flags and subcommands attached.
func NewRootCmd(ctx *AppContext) *cobra.Command {
	if ctx == nil {
		ctx = &AppContext{}
	}
	if ctx.BinName == "" {
		ctx.BinName = "onepixel"
	}
	if ctx.In == nil {
		ctx.In = os.Stdin
	}
	if ctx.Out == nil {
		ctx.Out = os.Stdout
	}
	if ctx.Err == nil {
		ctx.Err = os.Stderr
	}

	rootCmd := &cobra.Command{
		Use:           ctx.BinName,
		Short:         "CLI for the onepixel (1px.li) URL shortener",
		Long:          fmt.Sprintf("%s manages shortened URLs, link groups, analytics, billing, and admin operations for onepixel.", ctx.BinName),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	rootCmd.SetIn(ctx.In)
	rootCmd.SetOut(ctx.Out)
	rootCmd.SetErr(ctx.Err)

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&ctx.FlagAPIURL, "api-url", "", "Override the onepixel API base URL (env: ONEPIXEL_API_URL)")
	pf.StringVar(&ctx.FlagToken, "token", "", "Override the Bearer JWT token (env: ONEPIXEL_TOKEN)")
	pf.StringVar(&ctx.FlagAPIKey, "api-key", "", "Admin API key for admin commands (env: ONEPIXEL_API_KEY)")
	pf.StringVar(&ctx.FlagConfig, "config", "", "Path to config file (env: ONEPIXEL_CONFIG)")
	pf.BoolVar(&ctx.JSON, "json", false, "Output as JSON")
	pf.BoolVarP(&ctx.Quiet, "quiet", "q", false, "Minimal output, e.g. only short URLs")

	addAuthCommands(rootCmd, ctx)
	rootCmd.AddCommand(
		newShortenCmd(ctx),
		newURLsCmd(ctx),
		newURLsListCmd(ctx, "ls", []string{"list"}),
		newURLsGetCmd(ctx, "info", []string{"get"}),
		newURLsUpdateCmd(ctx, "update", []string{"edit"}),
		newGroupsCmd(ctx),
		newStatsCmd(ctx),
		newBillingCmd(ctx),
		newAdminCmd(ctx),
		newConfigCmd(ctx),
		newVersionCmd(ctx),
	)

	return rootCmd
}

func (a *AppContext) resolve() (*config.Resolved, error) {
	return config.Resolve(a.FlagConfig, a.FlagAPIURL, a.FlagToken, a.FlagAPIKey)
}

func (a *AppContext) newClient() (*api.Client, *config.Resolved, error) {
	res, err := a.resolve()
	if err != nil {
		return nil, nil, err
	}
	return api.NewClient(res.APIURL, res.Token, res.APIKey), res, nil
}

func (a *AppContext) requireAuth() (*api.Client, *config.Resolved, error) {
	client, res, err := a.newClient()
	if err != nil {
		return nil, nil, err
	}
	if api.NormalizeBearerToken(res.Token) == "" {
		return nil, nil, fmt.Errorf("not logged in; run '%s login' or set ONEPIXEL_TOKEN", a.BinName)
	}
	return client, res, nil
}

func (a *AppContext) requireAdminKey() (*api.Client, *config.Resolved, error) {
	client, res, err := a.newClient()
	if err != nil {
		return nil, nil, err
	}
	if res.APIKey == "" {
		return nil, nil, errors.New("admin API key required; pass --api-key or set ONEPIXEL_API_KEY")
	}
	return client, res, nil
}

func (a *AppContext) isInteractive() bool {
	f, ok := a.In.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func (a *AppContext) readPassword(prompt string) (string, error) {
	if f, ok := a.In.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		if prompt != "" {
			_, _ = fmt.Fprint(a.Err, prompt)
		}
		pw, err := term.ReadPassword(int(f.Fd()))
		_, _ = fmt.Fprintln(a.Err)
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimRight(string(pw), "\r\n"), nil
	}

	line, err := readLine(a.In)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password: %w", err)
	}
	return line, nil
}

func (a *AppContext) readEmail(prompt string) (string, error) {
	if a.isInteractive() && prompt != "" {
		_, _ = fmt.Fprint(a.Err, prompt)
	}
	line, err := readLine(a.In)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read email: %w", err)
	}
	return strings.TrimSpace(line), nil
}

func (a *AppContext) writeOutput(v any, textFn func() error) error {
	if a.JSON {
		return output.WriteJSON(a.Out, v)
	}
	return textFn()
}

// readLine reads a single line byte-by-byte from r so sequential prompts on a
// shared io.Reader do not lose bytes to an internal read buffer.
func readLine(r io.Reader) (string, error) {
	var buf []byte
	var b [1]byte
	for {
		n, err := r.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				return strings.TrimRight(string(buf), "\r"), nil
			}
			buf = append(buf, b[0])
		}
		if err != nil {
			if errors.Is(err, io.EOF) && len(buf) > 0 {
				return strings.TrimRight(string(buf), "\r"), nil
			}
			return "", err
		}
	}
}
