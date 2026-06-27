// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/larksuite/cli/errs"
	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
	"github.com/larksuite/cli/internal/identitydiag"
	"github.com/larksuite/cli/internal/output"
)

// Options holds all inputs for whoami.
type Options struct {
	Factory *cmdutil.Factory
	JSON    bool
	Verify  bool
	As      string
}

// identityView is the rendered view of the effective identity.
type identityView struct {
	As          string `json:"as"`
	Source      string `json:"source"`
	Available   bool   `json:"available"`
	TokenStatus string `json:"tokenStatus,omitempty"`
	OpenID      string `json:"openId,omitempty"`
	UserName    string `json:"userName,omitempty"`
	AppName     string `json:"appName,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	Verified    *bool  `json:"verified,omitempty"`
	VerifyError string `json:"verifyError,omitempty"`
}

type whoamiResult struct {
	Profile   string       `json:"profile"`
	AppID     string       `json:"appId"`
	Brand     string       `json:"brand"`
	DefaultAs string       `json:"defaultAs"`
	Identity  identityView `json:"identity"`
}

// NewCmdWhoami creates the top-level whoami command.
func NewCmdWhoami(f *cmdutil.Factory, runF func(*Options) error) *cobra.Command {
	opts := &Options{Factory: f}

	cmd := &cobra.Command{
		Use:   "whoami",
		Short: "Show the current effective identity",
		RunE: func(cmd *cobra.Command, args []string) error {
			if runF != nil {
				return runF(opts)
			}
			return whoamiRun(cmd, opts)
		},
	}

	cmd.Flags().BoolVar(&opts.JSON, "json", false, "structured JSON output")
	cmd.Flags().BoolVar(&opts.Verify, "verify", false, "verify token against server (requires network)")
	cmdutil.AddAPIIdentityFlag(context.Background(), cmd, f, &opts.As)
	cmdutil.DisableAuthCheck(cmd)
	cmdutil.SetRisk(cmd, "read")

	return cmd
}

// resolveSource mirrors Factory.ResolveAs's branch order so the reported
// source matches how the identity was actually resolved.
func resolveSource(cmd *cobra.Command, asFlag string, cfg *core.CliConfig, f *cmdutil.Factory, ctx context.Context) string {
	if f.ResolveStrictMode(ctx).ForcedIdentity() != "" {
		return "strictMode"
	}
	if cmd != nil && cmd.Flags().Changed("as") && asFlag != "" && asFlag != string(core.AsAuto) {
		return "flag"
	}
	if cfg.DefaultAs != "" && cfg.DefaultAs != core.AsAuto {
		return "defaultAs"
	}
	return "autoDetected"
}

func whoamiRun(cmd *cobra.Command, opts *Options) error {
	f := opts.Factory
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	config, err := f.Config()
	if err != nil {
		return err
	}

	as := f.ResolveAs(ctx, cmd, core.Identity(opts.As))
	if err := f.CheckIdentity(as, []string{"user", "bot"}); err != nil {
		return err
	}
	diag := identitydiag.Diagnose(ctx, f, config, opts.Verify)

	view := buildIdentityView(as, opts, diag)
	view.Source = resolveSource(cmd, opts.As, config, f, ctx)

	defaultAs := config.DefaultAs
	if defaultAs == "" {
		defaultAs = core.AsAuto
	}
	result := whoamiResult{
		Profile:   config.ProfileName,
		AppID:     config.AppID,
		Brand:     string(config.Brand),
		DefaultAs: string(defaultAs),
		Identity:  view,
	}

	if opts.JSON {
		output.PrintJson(f.IOStreams.Out, result)
	} else {
		printPretty(f.IOStreams.Out, result)
	}

	// Exit-code contract: snapshot is already on stdout; signal readiness via
	// a typed error so scripts can detect "not ready" via non-zero exit.
	// Verify-failure is checked first: on server rejection identitydiag sets
	// Available=false AND Verified=false, so the verify branch must fire before
	// the generic availability check or SubtypeTokenInvalid becomes dead code.
	if opts.Verify && view.Verified != nil && !*view.Verified {
		return errs.NewAuthenticationError(errs.SubtypeTokenInvalid,
			"identity verification failed").
			WithHint("run `lark-cli auth login` to re-authenticate")
	}
	if !view.Available {
		return errs.NewAuthenticationError(errs.SubtypeTokenMissing,
			"effective identity %q is not available", view.As).
			WithHint("run `lark-cli auth login` or configure bot credentials")
	}
	return nil
}

// buildIdentityView extracts the effective identity's fields from the
// diagnostics. tokenStatus vocabulary differs by identity (see spec §4.3):
// user → valid/needs_refresh/missing; bot → ready/not_configured.
func buildIdentityView(as core.Identity, opts *Options, diag identitydiag.Result) identityView {
	view := identityView{As: string(as)}

	var id identitydiag.Identity
	if as == core.AsBot {
		id = diag.Bot
		view.TokenStatus = id.Status
		view.AppName = id.AppName
	} else {
		id = diag.User
		ts := id.TokenStatus
		if ts == "" {
			ts = id.Status
		}
		view.TokenStatus = ts
		view.UserName = id.UserName
		view.ExpiresAt = id.ExpiresAt
	}
	view.Available = id.Available
	view.OpenID = id.OpenID

	if opts.Verify {
		view.Verified = id.Verified
		if id.Verified != nil && !*id.Verified {
			// id.Message is identitydiag's already-sanitized message; it must
			// never contain raw token / Authorization header / response body.
			view.VerifyError = id.Message
		}
	}
	return view
}

func printPretty(w io.Writer, r whoamiResult) {
	fmt.Fprintf(w, "Profile:   %s\n", r.Profile)
	fmt.Fprintf(w, "App:       %s (%s)\n", r.AppID, r.Brand)

	id := r.Identity
	suffix := ""
	if !id.Available {
		suffix = " — NOT available"
	}
	fmt.Fprintf(w, "Identity:  %s  (source: %s)%s\n", id.As, id.Source, suffix)

	if id.As == string(core.AsUser) && id.UserName != "" {
		fmt.Fprintf(w, "User:      %s (%s)\n", id.UserName, id.OpenID)
	}
	if id.As == string(core.AsBot) && id.OpenID != "" {
		if id.AppName != "" {
			fmt.Fprintf(w, "Bot:       %s (%s)\n", id.AppName, id.OpenID)
		} else {
			fmt.Fprintf(w, "Bot:       %s\n", id.OpenID)
		}
	}
	if id.TokenStatus != "" {
		if id.ExpiresAt != "" {
			fmt.Fprintf(w, "%s     %s (expires %s)\n", "Token:", id.TokenStatus, id.ExpiresAt)
		} else {
			fmt.Fprintf(w, "%s     %s\n", "Token:", id.TokenStatus)
		}
	}
	if id.Verified != nil {
		if *id.Verified {
			fmt.Fprintln(w, "Verified:  yes")
		} else {
			fmt.Fprintf(w, "Verified:  no (%s)\n", id.VerifyError)
		}
	}
}
