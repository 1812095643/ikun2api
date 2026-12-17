package workspace

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestVaultFlexiblePlatformImport(t *testing.T) {
	for _, p := range domain.Platforms() {
		rows := parseVaultImport(p.DisplayName + "|admin@example.test|TEST_ONLY")
		require.Len(t, rows, 1)
		require.Empty(t, rows[0].Error, p.ID)
		require.Equal(t, p.ID, vaultMatchPlatform(rows[0].Entry.Platform))
	}
	rows := parseVaultImport("a@example.test----name=TEST_ONLY----TESTONLYTESTONLY\nGemini|a@example.test|password|https://example.test/mail\n平台：千问；账号：cloud-user；API Key：TEST_ONLY\n\n平台=OpenAI\n登录邮箱=b@example.test\n2FA密钥: TEST_ONLY\n密码:  keep----literal  ")
	require.Len(t, rows, 4)
	for _, row := range rows {
		require.Empty(t, row.Error)
	}
	require.Equal(t, "name=TEST_ONLY", rows[0].Entry.Password)
	require.Empty(t, rows[0].Entry.Title)
	require.Empty(t, rows[0].Entry.Platform)
	require.Equal(t, "TESTONLYTESTONLY", rows[0].Entry.MFASecret)
	require.Equal(t, "https://example.test/mail", rows[1].Entry.MailURL)
	require.Equal(t, "qwen", rows[2].Entry.Platform)
	require.Equal(t, "cloud-user", rows[2].Entry.Login)
	require.Equal(t, " keep----literal  ", rows[3].Entry.Password)
	require.Equal(t, "TEST_ONLY", rows[3].Entry.MFASecret)
	require.Error(t, validateVaultEntry(&rows[0].Entry))
}

func TestVaultFlexibleNestedAndMappedImport(t *testing.T) {
	rows := parseVaultImport(`{"auth_mode":"chatgpt","tokens":{"access_token":"TEST_ONLY_A","refresh_token":"TEST_ONLY_R","id_token":"TEST_ONLY_ID"}}
{"平台":"Gemini","credentials":{"clientId":"TEST_ONLY_C","clientSecret":"TEST_ONLY_S","refreshToken":"TEST_ONLY_R"},"expires_in":3600}`)
	require.Len(t, rows, 2)
	for _, row := range rows {
		require.Empty(t, row.Error)
	}
	require.Equal(t, "openai", rows[0].Entry.Platform)
	require.Equal(t, "TEST_ONLY_ID", rows[0].Entry.IDToken)
	require.Equal(t, "TEST_ONLY_S", rows[1].Entry.ClientSecret)
	require.Contains(t, rows[1].Entry.Extra, "3600")
	require.Equal(t, "TEST_ONLY_R", rows[1].Entry.RefreshToken)
	raw := "first@example.test----pw----unspecified\nClaude|second@example.test|pw"
	rows = parseVaultImport(raw)
	require.Equal(t, 3, rows[0].UnknownColumn)
	require.NotEmpty(t, rows[0].Error)
	require.NotContains(t, rows[0].Error, "unspecified")
	rows = parseVaultWithFields(raw, map[int]string{1: "extra"})
	require.Empty(t, rows[0].Error)
	require.Equal(t, "unspecified", rows[0].Entry.Extra)
	require.Equal(t, "claude", rows[1].Entry.Platform)
	require.NotEmpty(t, parseVaultWithFields(raw, map[int]string{1: "title"})[0].Error)
	require.NotEmpty(t, parseVaultImport(`{"email":"a@example.test","access_token":"TEST_ONLY_A","accessToken":"TEST_ONLY_B"}`)[0].Error)
	require.NotEmpty(t, parseVaultImport(strings.Repeat("a@example.test----pw\n", 501))[0].Error)
	rows = parseVaultImport("TEST_ONLY_UNLABELED\n邮箱: person@example.test\n密码: sample")
	require.NotEmpty(t, rows[0].Error)
	require.Empty(t, rows[0].Entry.Title)
	rows = parseVaultImport("{\"platform\":\"gemini\",\"login\":\"workspace\"}\nOpenAI\na@example.test----pw----TESTONLYTESTONLY")
	require.Len(t, rows, 2)
	require.Equal(t, "openai", rows[1].Entry.Platform)
	require.Equal(t, "TESTONLYTESTONLY", rows[1].Entry.MFASecret)
}

func TestVaultMultiPlatformPostgres(t *testing.T) {
	h, r := toolsPostgresFixture(t)
	_, err := h.db.Exec(`UPDATE accounts SET platform='openai',name='one@example.test' WHERE id IN (1,2);
    UPDATE accounts SET name='both@example.test' WHERE id IN (3,4); UPDATE accounts SET platform='gemini' WHERE id=4`)
	require.NoError(t, err)
	preview := func(args map[string]any) []vaultParseRow {
		t.Helper()
		status, body := toolsRequest(t, r, "POST", "/vault/preview", args)
		require.Equal(t, 200, status)
		raw, _ := json.Marshal(body["data"])
		var out struct {
			Rows []vaultParseRow `json:"rows"`
		}
		require.NoError(t, json.Unmarshal(raw, &out))
		return out.Rows
	}
	args := map[string]any{"raw": "one@example.test----TEST_ONLY----TESTONLYTESTONLY\nboth@example.test----pw----TEST_MFA\ngemini|one@example.test|pw\n平台: Qwen\nAPI Key: TEST_ONLY_A\n\n平台: Qwen\nAPI Key: TEST_ONLY_B"}
	rows := preview(args)
	require.Len(t, rows, 5)
	require.Equal(t, "openai", rows[0].Entry.Platform)
	require.Empty(t, rows[1].Entry.Platform)
	require.NotEmpty(t, rows[1].Error)
	args["platforms"] = map[int]string{2: "gemini"}
	args["fields"] = map[int]string{2: "mfa_secret"}
	rows = preview(args)
	entries := []vaultEntry{}
	for _, row := range rows {
		require.Empty(t, row.Error)
		entries = append(entries, row.Entry)
	}
	require.Equal(t, "TEST_MFA", entries[1].MFASecret)
	status, _ := toolsRequest(t, r, "POST", "/vault/import", map[string]any{"items": entries, "batch_id": uuid.NewString()})
	require.Equal(t, 200, status)
	status, body := toolsRequest(t, r, "GET", "/vault", nil)
	require.Equal(t, 200, status)
	require.Equal(t, float64(5), body["data"].(map[string]any)["total"])
	wire, _ := json.Marshal(body)
	for _, value := range []string{"TEST_ONLY", "TEST_MFA", "TESTONLYTESTONLY"} {
		require.NotContains(t, string(wire), value)
	}
	rows = preview(args)
	for _, row := range rows {
		require.Equal(t, "skip", row.Entry.Action)
		require.NotEmpty(t, row.Entry.ExistingID)
	}
	status, body = toolsRequest(t, r, "POST", "/vault/"+rows[1].Entry.ExistingID+"/reveal", map[string]string{"field": "mfa_secret"})
	require.Equal(t, 200, status)
	require.Equal(t, "TEST_MFA", body["data"].(map[string]any)["value"])
	status, body = toolsRequest(t, r, "GET", "/vault?query=one%40example.test", nil)
	require.Equal(t, 200, status)
	require.Equal(t, float64(2), body["data"].(map[string]any)["total"])
}
