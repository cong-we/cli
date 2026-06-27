// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"context"
	"testing"

	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
)

func TestResolveSource(t *testing.T) {
	f, _, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "a", AppSecret: "secret", Brand: core.BrandFeishu})
	ctx := context.Background()

	// defaultAs 配置
	cfg := &core.CliConfig{DefaultAs: core.AsUser}
	cmd := NewCmdWhoami(f, nil)
	if got := resolveSource(cmd, "", cfg, f, ctx); got != "defaultAs" {
		t.Errorf("defaultAs case = %q, want defaultAs", got)
	}

	// 显式 --as
	cmd2 := NewCmdWhoami(f, nil)
	_ = cmd2.Flags().Set("as", "bot")
	if got := resolveSource(cmd2, "bot", cfg, f, ctx); got != "flag" {
		t.Errorf("flag case = %q, want flag", got)
	}

	// 无 --as 无 defaultAs → autoDetected
	emptyCfg := &core.CliConfig{}
	cmd3 := NewCmdWhoami(f, nil)
	if got := resolveSource(cmd3, "", emptyCfg, f, ctx); got != "autoDetected" {
		t.Errorf("auto case = %q, want autoDetected", got)
	}
}

func TestNewCmdWhoami_Metadata(t *testing.T) {
	f, _, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu})
	cmd := NewCmdWhoami(f, nil)

	if cmd.Use != "whoami" {
		t.Fatalf("Use = %q, want whoami", cmd.Use)
	}
	for _, name := range []string{"json", "verify", "as"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("flag --%s not registered", name)
		}
	}
}
