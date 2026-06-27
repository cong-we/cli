// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
	"github.com/larksuite/cli/internal/httpmock"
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

func runWhoami(t *testing.T, cfg *core.CliConfig, args ...string) (whoamiResult, *cmdutil.Factory, error) {
	t.Helper()
	f, stdout, _, _ := cmdutil.TestFactory(t, cfg)
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs(args)
	err := cmd.Execute()
	var got whoamiResult
	_ = json.Unmarshal(stdout.Bytes(), &got)
	return got, f, err
}

func TestWhoami_BotSnapshotJSON(t *testing.T) {
	// 无 user 登录 → 自动探测 bot,本地可用
	got, _, err := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu}, "--json")
	if err != nil {
		t.Fatalf("whoami error = %v", err)
	}
	if got.Identity.As != "bot" {
		t.Errorf("identity.as = %q, want bot", got.Identity.As)
	}
	if got.Identity.Source != "autoDetected" {
		t.Errorf("identity.source = %q, want autoDetected", got.Identity.Source)
	}
	if !got.Identity.Available {
		t.Errorf("bot should be available")
	}
	if got.Identity.TokenStatus != "ready" {
		t.Errorf("tokenStatus = %q, want ready", got.Identity.TokenStatus)
	}
}

func TestWhoami_AsOverrideSetsFlagSource(t *testing.T) {
	got, _, _ := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu}, "--json", "--as", "bot")
	if got.Identity.Source != "flag" {
		t.Errorf("source = %q, want flag", got.Identity.Source)
	}
}

func TestWhoami_UnavailableReturnsError(t *testing.T) {
	// defaultAs=user 但没有 user 登录 → 生效身份 user 不可用 → 非零(返回 error)
	_, _, err := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu, DefaultAs: core.AsUser}, "--json")
	if err == nil {
		t.Fatalf("expected error for unavailable identity, got nil")
	}
}

func runWhoamiVerify(t *testing.T, stub *httpmock.Stub, args ...string) (whoamiResult, *bytes.Buffer, error) {
	t.Helper()
	f, stdout, _, reg := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu})
	reg.Register(stub)
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs(args)
	err := cmd.Execute()
	var got whoamiResult
	_ = json.Unmarshal(stdout.Bytes(), &got)
	return got, stdout, err
}

func TestWhoami_VerifySuccess(t *testing.T) {
	stub := &httpmock.Stub{
		Method: http.MethodGet,
		URL:    "/open-apis/bot/v3/info",
		Body: map[string]interface{}{
			"code": 0, "msg": "ok",
			"bot": map[string]interface{}{"open_id": "ou_bot", "app_name": "diag bot"},
		},
	}
	got, _, err := runWhoamiVerify(t, stub, "--json", "--as", "bot", "--verify")
	if err != nil {
		t.Fatalf("verify success error = %v", err)
	}
	if got.Identity.Verified == nil || !*got.Identity.Verified {
		t.Fatalf("verified = %v, want true", got.Identity.Verified)
	}
}

func TestWhoami_VerifyFailureSanitized(t *testing.T) {
	stub := &httpmock.Stub{
		Method: http.MethodGet,
		URL:    "/open-apis/bot/v3/info",
		Body: map[string]interface{}{
			"code": 99991663, "msg": "tenant access token invalid",
		},
	}
	got, _, err := runWhoamiVerify(t, stub, "--json", "--as", "bot", "--verify")
	if err == nil {
		t.Fatalf("expected non-nil error on verify failure")
	}
	if got.Identity.Verified == nil || *got.Identity.Verified {
		t.Fatalf("verified = %v, want false", got.Identity.Verified)
	}
	if got.Identity.VerifyError == "" {
		t.Fatalf("verifyError should be populated on failure")
	}
	// 安全条件(security review CONDITIONAL_PASS):verifyError 不得回带凭据。
	for _, leak := range []string{"secret", "Bearer", "Authorization"} {
		if strings.Contains(got.Identity.VerifyError, leak) {
			t.Errorf("verifyError leaks %q: %s", leak, got.Identity.VerifyError)
		}
	}
}

func TestWhoami_PrettyOutput(t *testing.T) {
	f, stdout, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "secret", Brand: core.BrandFeishu})
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs(nil) // 默认非 json
	_ = cmd.Execute()

	out := stdout.String()
	for _, want := range []string{"Profile:", "App:", "Identity:", "Token:"} {
		if !strings.Contains(out, want) {
			t.Errorf("pretty output missing %q\n--- got ---\n%s", want, out)
		}
	}
}
