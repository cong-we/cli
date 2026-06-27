// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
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
	if cmd != nil && cmd.Flags().Changed("as") && asFlag != "" && asFlag != string(core.AsAuto) {
		return "flag"
	}
	if f.ResolveStrictMode(ctx).ForcedIdentity() != "" {
		return "strictMode"
	}
	if cfg.DefaultAs != "" && cfg.DefaultAs != core.AsAuto {
		return "defaultAs"
	}
	return "autoDetected"
}

// whoamiRun is a minimal stub in Task 1 (keeps the package compiling); Task 3
// replaces it with the real implementation.
func whoamiRun(cmd *cobra.Command, opts *Options) error {
	return nil
}
