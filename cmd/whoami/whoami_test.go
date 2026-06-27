// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"testing"

	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
)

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
