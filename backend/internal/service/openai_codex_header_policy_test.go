package service

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCodexHeaderProjectionRejectsMixedCaseAliases(t *testing.T) {
	for _, mode := range []codexHeaderTransport{codexHeaderHTTP, codexHeaderWebSocket} {
		headers := http.Header{
			"Authorization":       {"Bearer upstream-owned"},
			"Chatgpt-Account-Id":  {"selected-account"},
			"uSeR-aGeNt":          {"client/999.0.0"},
			"vErSiOn":             {"999.0.0"},
			"tHrEaD_Id":           {"legacy-thread"},
			"X-uNrEvIeWeD-aUdIt":  {"client-version=999.0.0"},
			"X-OAI-ATTESTATION":   {"client-proof"},
			"Cookie":              {"__oailb=route; account_session=must-not-reuse"},
			"X-Stainless-Timeout": {"120000"},
			"session-id":          {"session-owner"},
			"oPeNaI-BeTa":         {"unreviewed-future-beta"},
		}
		projectCodexOutboundHeaders(headers, mode, chatgptCodexURL)
		require.Equal(t, "Bearer upstream-owned", headers.Get("Authorization"))
		require.Equal(t, "selected-account", headers.Get("ChatGPT-Account-ID"))
		require.Equal(t, CodexCanonicalClientVersion(), headers.Get("version"))
		require.NotContains(t, headers.Get("User-Agent"), "999.0.0")
		require.Equal(t, "__oailb=route", headers.Get("Cookie"), "only reviewed upstream routing cookies survive")
		require.Empty(t, headers.Get("X-Stainless-Timeout"))
		for key := range headers {
			require.False(t, strings.EqualFold("thread_id", key))
			require.False(t, strings.EqualFold("x-unreviewed-audit", key))
			require.False(t, strings.EqualFold("x-oai-attestation", key))
		}
		require.Equal(t, "session-owner", headers.Get("thread-id"))
		if mode == codexHeaderWebSocket {
			require.Equal(t, openAIWSBetaV2Value, headers.Get("OpenAI-Beta"))
		} else {
			require.Empty(t, headers.Get("OpenAI-Beta"))
		}
		once := headers.Clone()
		projectCodexOutboundHeaders(headers, mode, chatgptCodexURL)
		require.Equal(t, once, headers, "repeated finalization must not drift identity or state")
	}
}

func TestCodexLegacyCompactHasExplicitNarrowHeaderContract(t *testing.T) {
	headers := http.Header{
		"Session_id":              {"legacy-session"},
		"Thread_id":               {"never-allowed"},
		"Conversation_id":         {"never-allowed"},
		"X-Codex-Installation-Id": {"body-only"},
		"X-New-Audit":             {"unknown"},
		"Openai-Beta":             {"responses=experimental"},
	}
	projectCodexOutboundHeaders(headers, codexHeaderLegacyCompact, chatgptCodexURL)
	require.Equal(t, "legacy-session", headers.Get("session_id"))
	require.Equal(t, "application/json", headers.Get("Accept"))
	for _, name := range []string{"thread_id", "conversation_id", "x-codex-installation-id", "x-new-audit", "OpenAI-Beta"} {
		require.Empty(t, headers.Get(name), name)
	}
	projectCodexOutboundHeaders(headers, codexHeaderHTTP, chatgptCodexURL)
	require.Empty(t, headers.Get("session_id"), "legacy allowances must never leak into ordinary Responses")
	require.Equal(t, "text/event-stream", headers.Get("Accept"))
}

func TestCodexHeaderProjectionPreservesResidencyButDropsGuardian(t *testing.T) {
	for _, mode := range []codexHeaderTransport{codexHeaderHTTP, codexHeaderWebSocket} {
		headers := http.Header{
			"x-openai-internal-codex-residency": {"us"},
			"x-codex-guardian":                  {"reviewer"},
			"OpenAI-Organization":               {"org-account-override"},
		}
		projectCodexOutboundHeaders(headers, mode, chatgptCodexURL)
		require.Equal(t, "us", headers.Get("X-Openai-Internal-Codex-Residency"))
		require.Empty(t, headers.Get("X-Codex-Guardian"))
		require.Equal(t, "org-account-override", headers.Get("Openai-Organization"))
	}
}

func TestCodexResponsesExclusionsPreserveExplicitPolicy(t *testing.T) {
	for _, mode := range []codexHeaderTransport{codexHeaderHTTP, codexHeaderWebSocket} {
		for _, explicit := range []string{"tools", "usage.attribution", ""} {
			headers := http.Header{"x-CoDeX-ExClUdE": {explicit}, "x-codex-exclude-stream-fields": {explicit}}
			projectCodexOutboundHeaders(headers, mode, chatgptCodexURL)
			require.Equal(t, explicit, headers.Get("x-codex-exclude"))
			require.Equal(t, explicit, headers.Get("x-codex-exclude-stream-fields"))
		}
		headers := http.Header{}
		projectCodexOutboundHeaders(headers, mode, chatgptCodexURL)
		require.Equal(t, "tools,usage.attribution", headers.Get("x-codex-exclude"))
		require.Equal(t, "delta.sequence_number,reasoning.added.encrypted_content", headers.Get("x-codex-exclude-stream-fields"))
	}
	headers := http.Header{"X-Codex-Exclude": {"tools"}, "X-Codex-Exclude-Stream-Fields": {"delta.sequence_number"}}
	projectCodexOutboundHeaders(headers, codexHeaderLegacyCompact, chatgptCodexURL)
	require.Empty(t, headers.Get("x-codex-exclude"))
	require.Empty(t, headers.Get("x-codex-exclude-stream-fields"))
}

func TestCodexInstallationHeaderRequiresTrustedAuthenticatedDestination(t *testing.T) {
	for _, destination := range []string{
		"https://api.openai.com/v1/responses", "https://api.openai.com.:443/v1/responses",
		"wss://chatgpt.com/backend-api/codex/responses", "https://us.chatgpt-staging.com/responses",
		"https://mtls-eu.api.openai.com/v1/responses", "https://chat.openai.com/backend-api/responses",
	} {
		h := http.Header{"Authorization": {"Bearer token"}, "x-codex-installation-id": {"canonical-id"}}
		projectCodexOutboundHeaders(h, codexHeaderHTTP, destination)
		require.Equal(t, "canonical-id", h.Get("x-codex-installation-id"), destination)
	}
	for _, destination := range []string{
		"", "http://chatgpt.com/responses", "ws://chatgpt.com/responses", "https://chatgpt.com:8443/responses",
		"https://chatgpt.com/responses#fragment", "https://chatgpt.com/responses#", "https://user@chatgpt.com/responses",
		"https://api.openai.com.evil.test/responses", "https://evilchatgpt.com/responses", "https://custom.test/responses",
		"https://unknown.api.openai.com/responses", "https://foo.chat.openai.com/responses", "https://api.openai.com../responses",
	} {
		h := http.Header{"Authorization": {"Bearer token"}, "X-Codex-Installation-Id": {"canonical-id"}}
		projectCodexOutboundHeaders(h, codexHeaderWebSocket, destination)
		require.Empty(t, h.Get("x-codex-installation-id"), destination)
	}
	for _, auth := range []string{"", "Bearer", "Bearer   ", "Basic token"} {
		h := http.Header{"Authorization": {auth}, "X-Codex-Installation-Id": {"canonical-id"}}
		projectCodexOutboundHeaders(h, codexHeaderHTTP, chatgptCodexURL)
		require.Empty(t, h.Get("x-codex-installation-id"), auth)
	}
	for _, id := range []string{"", "   "} {
		h := http.Header{"Authorization": {"Bearer token"}, "X-Codex-Installation-Id": {id}}
		projectCodexOutboundHeaders(h, codexHeaderHTTP, chatgptCodexURL)
		require.Empty(t, h.Get("x-codex-installation-id"))
	}
}

func TestCodexInstallationHeaderAcceptsSignedAgentAssertion(t *testing.T) {
	key, _ := newTestAgentIdentityKey(t)
	assertion, err := buildAgentAssertion(key, time.Now())
	require.NoError(t, err)
	for _, mode := range []codexHeaderTransport{codexHeaderHTTP, codexHeaderWebSocket} {
		h := http.Header{"Authorization": {assertion}, "X-Codex-Installation-Id": {"canonical-agent-installation"}}
		projectCodexOutboundHeaders(h, mode, chatgptCodexURL)
		require.Equal(t, "canonical-agent-installation", h.Get("x-codex-installation-id"))
		projectCodexOutboundHeaders(h, mode, "https://custom.example/responses")
		require.Empty(t, h.Get("x-codex-installation-id"))
	}
	for _, value := range []string{"AgentAssertion", "AgentAssertion   ", "AgentAssertion malformed credential", "Unknown token"} {
		require.False(t, hasCodexOutboundAuthentication(value), value)
	}
}
