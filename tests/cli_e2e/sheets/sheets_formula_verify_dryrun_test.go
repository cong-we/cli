// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package sheets

import (
	"context"
	"strings"
	"testing"
	"time"

	clie2e "github.com/larksuite/cli/tests/cli_e2e"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// TestSheets_FormulaVerifyDryRun pins the +formula-verify request shape: a
// single POST against the One-OpenAPI invoke_read endpoint carrying
// tool_name=verify_formula and a JSON-string input field that matches the
// canonical verify_formula schema (excel_id required; sheet_ids / ranges /
// error_types / max_locations_per_error / cell_limit optional).
func TestSheets_FormulaVerifyDryRun(t *testing.T) {
	setSheetsDryRunEnv(t)

	t.Run("workbook-wide scan with defaults", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		t.Cleanup(cancel)

		result, err := clie2e.RunCmd(ctx, clie2e.Request{
			Args: []string{
				"sheets", "+formula-verify",
				"--spreadsheet-token", "shtDryRun",
				"--dry-run",
			},
			DefaultAs: "user",
		})
		require.NoError(t, err)
		result.AssertExitCode(t, 0)

		out := result.Stdout
		require.Equal(t, "verify_formula", gjson.Get(out, "api.0.body.tool_name").String(), "stdout:\n%s", out)
		require.Equal(t, "/open-apis/sheet_ai/v2/spreadsheets/shtDryRun/tools/invoke_read",
			gjson.Get(out, "api.0.url").String(), "stdout:\n%s", out)
		require.Equal(t, "POST", gjson.Get(out, "api.0.method").String(), "stdout:\n%s", out)

		toolInput := gjson.Get(out, "tool_input")
		require.True(t, toolInput.Exists(), "tool_input must be surfaced for humans; stdout:\n%s", out)
		require.Equal(t, "shtDryRun", toolInput.Get("excel_id").String())
		// Workbook-wide scan: no selector keys must leak when both --sheet-id and --sheet-name are omitted.
		require.False(t, toolInput.Get("sheet_ids").Exists(), "sheet_ids must be omitted for workbook-wide scan")
		require.False(t, toolInput.Get("sheet_names").Exists(), "sheet_names must be omitted for workbook-wide scan")
	})

	t.Run("multi sheet ids + ranges + filters + caps", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		t.Cleanup(cancel)

		result, err := clie2e.RunCmd(ctx, clie2e.Request{
			Args: []string{
				"sheets", "+formula-verify",
				"--url", "https://example.feishu.cn/sheets/shtDryRun",
				"--sheet-id", "sheetA",
				"--sheet-id", "sheetB",
				"--range", "A1:Z100",
				"--error-type", "#DIV/0!",
				"--error-type", "#REF!",
				"--max-locations", "10",
				"--cell-limit", "20000",
				"--dry-run",
			},
			DefaultAs: "user",
		})
		require.NoError(t, err)
		result.AssertExitCode(t, 0)

		toolInput := gjson.Get(result.Stdout, "tool_input")
		require.Equal(t, "shtDryRun", toolInput.Get("excel_id").String())

		ids := toolInput.Get("sheet_ids").Array()
		require.Len(t, ids, 2, "stdout:\n%s", result.Stdout)
		require.Equal(t, "sheetA", ids[0].String())
		require.Equal(t, "sheetB", ids[1].String())

		ranges := toolInput.Get("ranges").Array()
		require.Len(t, ranges, 1)
		require.Equal(t, "A1:Z100", ranges[0].String())

		types := toolInput.Get("error_types").Array()
		require.Len(t, types, 2)
		require.Equal(t, "#DIV/0!", types[0].String())
		require.Equal(t, "#REF!", types[1].String())

		require.Equal(t, int64(10), toolInput.Get("max_locations_per_error").Int())
		require.Equal(t, int64(20000), toolInput.Get("cell_limit").Int())
	})
}

// TestSheets_FormulaVerifyRejectsBothSelectors locks the "at most one
// selector" rule: --sheet-id and --sheet-name are mutually exclusive (both
// empty = scan workbook-wide; both set = ambiguous input).
func TestSheets_FormulaVerifyRejectsBothSelectors(t *testing.T) {
	setSheetsDryRunEnv(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	result, err := clie2e.RunCmd(ctx, clie2e.Request{
		Args: []string{
			"sheets", "+formula-verify",
			"--spreadsheet-token", "shtDryRun",
			"--sheet-id", "sheetA",
			"--sheet-name", "Sheet1",
			"--dry-run",
		},
		DefaultAs: "user",
	})
	require.NoError(t, err)
	result.AssertExitCode(t, 2)

	combined := result.Stdout + "\n" + result.Stderr
	if !strings.Contains(combined, "mutually exclusive") {
		t.Fatalf("expected mutual exclusivity error; stdout:\n%s\nstderr:\n%s", result.Stdout, result.Stderr)
	}
}
