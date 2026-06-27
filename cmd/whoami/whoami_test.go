// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package whoami

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/larksuite/cli/errs"
	larkauth "github.com/larksuite/cli/internal/auth"
	"github.com/larksuite/cli/internal/cmdutil"
	"github.com/larksuite/cli/internal/core"
	"github.com/larksuite/cli/internal/httpmock"
)

func TestResolveSource(t *testing.T) {
	f, _, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "a", AppSecret: "test-secret", Brand: core.BrandFeishu})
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
	f, _, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu})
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
	got, _, err := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu}, "--json")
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
	got, _, _ := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu}, "--json", "--as", "bot")
	if got.Identity.Source != "flag" {
		t.Errorf("source = %q, want flag", got.Identity.Source)
	}
}

func TestWhoami_UnavailableReturnsError(t *testing.T) {
	// defaultAs=user 但没有 user 登录 → 生效身份 user 不可用 → 非零(返回 error)
	_, _, err := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu, DefaultAs: core.AsUser}, "--json")
	if err == nil {
		t.Fatalf("expected error for unavailable identity, got nil")
	}
	var authErr *errs.AuthenticationError
	if !errors.As(err, &authErr) {
		t.Fatalf("error type = %T, want *errs.AuthenticationError", err)
	}
	if authErr.Subtype != errs.SubtypeTokenMissing {
		t.Errorf("error subtype = %q, want %q", authErr.Subtype, errs.SubtypeTokenMissing)
	}
	p, ok := errs.ProblemOf(err)
	if !ok {
		t.Fatalf("errs.ProblemOf(err) = false, want true")
	}
	if p.Category != errs.CategoryAuthentication {
		t.Errorf("problem.Category = %q, want %q", p.Category, errs.CategoryAuthentication)
	}
	if p.Subtype != errs.SubtypeTokenMissing {
		t.Errorf("problem.Subtype = %q, want %q", p.Subtype, errs.SubtypeTokenMissing)
	}
}

func runWhoamiVerify(t *testing.T, stub *httpmock.Stub, args ...string) (whoamiResult, error) {
	t.Helper()
	f, stdout, _, reg := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu})
	reg.Register(stub)
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs(args)
	err := cmd.Execute()
	var got whoamiResult
	_ = json.Unmarshal(stdout.Bytes(), &got)
	return got, err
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
	got, err := runWhoamiVerify(t, stub, "--json", "--as", "bot", "--verify")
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
	got, err := runWhoamiVerify(t, stub, "--json", "--as", "bot", "--verify")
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
	// FIX 1 regression lock: server-rejection must return SubtypeTokenInvalid,
	// not SubtypeTokenMissing. identitydiag sets Available=false AND
	// Verified=false on rejection; verify branch must fire first.
	var authErr *errs.AuthenticationError
	if !errors.As(err, &authErr) {
		t.Fatalf("error type = %T, want *errs.AuthenticationError", err)
	}
	if authErr.Subtype != errs.SubtypeTokenInvalid {
		t.Errorf("error subtype = %q, want %q", authErr.Subtype, errs.SubtypeTokenInvalid)
	}
	p, ok := errs.ProblemOf(err)
	if !ok {
		t.Fatalf("errs.ProblemOf(err) = false, want true")
	}
	if p.Category != errs.CategoryAuthentication {
		t.Errorf("problem.Category = %q, want %q", p.Category, errs.CategoryAuthentication)
	}
	if p.Subtype != errs.SubtypeTokenInvalid {
		t.Errorf("problem.Subtype = %q, want %q", p.Subtype, errs.SubtypeTokenInvalid)
	}
}

func TestWhoami_PrettyOutput(t *testing.T) {
	f, stdout, _, _ := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu})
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

// FIX 3a: when the effective identity is unavailable, the Identity line must
// carry the "— NOT available" suffix.
func TestWhoami_PrettyOutputUnavailable(t *testing.T) {
	// DefaultAs=user but no user logged in → user identity unavailable.
	f, stdout, _, _ := cmdutil.TestFactory(t, &core.CliConfig{
		AppID:     "test-app",
		AppSecret: "test-secret",
		Brand:     core.BrandFeishu,
		DefaultAs: core.AsUser,
	})
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs(nil) // pretty (no --json)
	_ = cmd.Execute()

	out := stdout.String()
	if !strings.Contains(out, "— NOT available") {
		t.Errorf("pretty output for unavailable identity should contain '— NOT available'\n--- got ---\n%s", out)
	}
}

// FIX 3b: when --verify succeeds, pretty output must include a "Verified:" line.
func TestWhoami_PrettyOutputVerified(t *testing.T) {
	stub := &httpmock.Stub{
		Method: http.MethodGet,
		URL:    "/open-apis/bot/v3/info",
		Body: map[string]interface{}{
			"code": 0, "msg": "ok",
			"bot": map[string]interface{}{"open_id": "ou_bot", "app_name": "diag bot"},
		},
	}
	f, stdout, _, reg := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu})
	reg.Register(stub)
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs([]string{"--as", "bot", "--verify"}) // pretty (no --json)
	_ = cmd.Execute()

	out := stdout.String()
	if !strings.Contains(out, "Verified:") {
		t.Errorf("pretty output after successful --verify should contain 'Verified:'\n--- got ---\n%s", out)
	}
}

// TestWhoami_PrettyOutputBot verifies that --as bot --verify pretty output includes the Bot: line.
func TestWhoami_PrettyOutputBot(t *testing.T) {
	stub := &httpmock.Stub{
		Method: http.MethodGet,
		URL:    "/open-apis/bot/v3/info",
		Body: map[string]interface{}{
			"code": 0, "msg": "ok",
			"bot": map[string]interface{}{"open_id": "ou_bot_xyz", "app_name": "mybot"},
		},
	}
	f, stdout, _, reg := cmdutil.TestFactory(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu})
	reg.Register(stub)
	cmd := NewCmdWhoami(f, nil)
	cmd.SetArgs([]string{"--as", "bot", "--verify"}) // pretty (no --json)
	_ = cmd.Execute()

	out := stdout.String()
	if !strings.Contains(out, "Bot:") {
		t.Errorf("pretty output after bot --verify should contain 'Bot:'\n--- got ---\n%s", out)
	}
	if !strings.Contains(out, "mybot") {
		t.Errorf("pretty output after bot --verify should contain app name 'mybot'\n--- got ---\n%s", out)
	}
}

// TestWhoami_InvalidAsRejected verifies that --as garbage is rejected before
// any output is written, returning a *errs.ValidationError with SubtypeInvalidArgument.
func TestWhoami_InvalidAsRejected(t *testing.T) {
	got, _, err := runWhoami(t, &core.CliConfig{AppID: "test-app", AppSecret: "test-secret", Brand: core.BrandFeishu}, "--json", "--as", "garbage")
	if err == nil {
		t.Fatalf("expected non-nil error for --as garbage, got nil")
	}
	var valErr *errs.ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("error type = %T, want *errs.ValidationError", err)
	}
	if valErr.Subtype != errs.SubtypeInvalidArgument {
		t.Errorf("error subtype = %q, want %q", valErr.Subtype, errs.SubtypeInvalidArgument)
	}
	if valErr.Param != "--as" {
		t.Errorf("error param = %q, want \"--as\"", valErr.Param)
	}
	p, ok := errs.ProblemOf(err)
	if !ok {
		t.Fatalf("errs.ProblemOf(err) = false, want true")
	}
	if p.Category != errs.CategoryValidation {
		t.Errorf("problem.Category = %q, want %q", p.Category, errs.CategoryValidation)
	}
	if p.Subtype != errs.SubtypeInvalidArgument {
		t.Errorf("problem.Subtype = %q, want %q", p.Subtype, errs.SubtypeInvalidArgument)
	}
	// No output should have been written before the early return.
	if got.Identity.As != "" {
		t.Errorf("identity.as = %q, want empty (no output on invalid --as)", got.Identity.As)
	}
}

// FIX 2: exercise the user path end-to-end (local only, no --verify).
func TestWhoami_UserSnapshotJSON(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LARKSUITE_CLI_DATA_DIR", t.TempDir())

	cfg := &core.CliConfig{
		AppID:      "test-app-user",
		AppSecret:  "test-secret",
		Brand:      core.BrandFeishu,
		UserOpenId: "ou_user",
		UserName:   "Alice",
		DefaultAs:  core.AsUser,
	}
	now := time.Now()
	if err := larkauth.SetStoredToken(&larkauth.StoredUAToken{
		AppId:            cfg.AppID,
		UserOpenId:       cfg.UserOpenId,
		AccessToken:      "xxxx",
		RefreshToken:     "xxxx",
		ExpiresAt:        now.Add(time.Hour).UnixMilli(),
		RefreshExpiresAt: now.Add(24 * time.Hour).UnixMilli(),
		GrantedAt:        now.Add(-time.Hour).UnixMilli(),
		Scope:            "offline_access",
	}); err != nil {
		t.Fatalf("SetStoredToken() error = %v", err)
	}

	got, _, err := runWhoami(t, cfg, "--json")
	if err != nil {
		t.Fatalf("whoami user error = %v", err)
	}
	if got.Identity.As != "user" {
		t.Errorf("identity.as = %q, want user", got.Identity.As)
	}
	if got.Identity.Source != "defaultAs" {
		t.Errorf("identity.source = %q, want defaultAs", got.Identity.Source)
	}
	if !got.Identity.Available {
		t.Errorf("user identity should be available")
	}
	if got.Identity.TokenStatus != "valid" {
		t.Errorf("tokenStatus = %q, want valid", got.Identity.TokenStatus)
	}
	if got.Identity.UserName != "Alice" {
		t.Errorf("userName = %q, want Alice", got.Identity.UserName)
	}
	if got.Identity.OpenID != "ou_user" {
		t.Errorf("openId = %q, want ou_user", got.Identity.OpenID)
	}
}
