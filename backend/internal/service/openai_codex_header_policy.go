package service

import (
	"net/http"
	"net/url"
	"strings"
)

// 旧版 compact 仅采用单次 JSON 契约，不复用 Responses 流式请求头。
type codexHeaderTransport uint8

const (
	codexHeaderHTTP codexHeaderTransport = iota
	codexHeaderWebSocket
	codexHeaderLegacyCompact
)

// HTTP 和 WebSocket 对客户端提供的可选上下文头使用相同的准入规则。
var codexConditionalRequestHeaderNames = [...]string{
	"x-codex-parent-thread-id",
	"x-openai-subagent",
	"x-openai-memgen-request",
	"x-responsesapi-include-timing-metrics",
	"x-openai-internal-codex-residency",
}

func isCodexConditionalRequestHeader(name string) bool {
	for _, allowed := range codexConditionalRequestHeaderNames {
		if name == allowed {
			return true
		}
	}
	return false
}

func isCodexResponsesExclusionHeader(name string) bool {
	return name == "x-codex-exclude" || name == "x-codex-exclude-stream-fields"
}

// 带身份信息的安装标识只允许发往可信 HTTPS 或 WSS 目标。
func isTrustedCodexInstallationDestination(destination string) bool {
	u, err := url.Parse(destination)
	if err != nil || strings.Contains(destination, "#") || u.User != nil || u.Opaque != "" {
		return false
	}
	if u.Scheme != "https" && u.Scheme != "wss" {
		return false
	}
	if port := u.Port(); port != "" && port != "443" {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	switch host {
	case "api.openai.com", "gov.api.openai.com", "us.api.openai.com", "eu.api.openai.com",
		"au.api.openai.com", "ca.api.openai.com", "jp.api.openai.com", "in.api.openai.com",
		"sg.api.openai.com", "kr.api.openai.com", "gb.api.openai.com", "ae.api.openai.com",
		"mtls.api.openai.com", "mtls-us.api.openai.com", "mtls-eu.api.openai.com",
		"api.openai.org", "api.openai-staging.com", "chatgpt.com", "chat.openai.com", "chatgpt-staging.com":
		return true
	}
	return strings.HasSuffix(host, ".chatgpt.com") || strings.HasSuffix(host, ".chatgpt-staging.com")
}

func codexOutboundHeaderAllowed(name string, transport codexHeaderTransport) bool {
	switch name {
	case "authorization", "chatgpt-account-id", "x-openai-fedramp", "cookie",
		"user-agent", "originator", "version", "accept", "content-type", "content-encoding",
		"session-id", "thread-id", "x-client-request-id",
		"x-codex-window-id", "x-codex-turn-metadata", "x-codex-turn-state",
		"x-codex-beta-features", "x-codex-routing-hint",
		responsesLiteHeaderKey,
		"openai-organization", "openai-project":
		return true
	case "openai-beta":
		return transport == codexHeaderWebSocket
	case "x-codex-installation-id", "x-codex-exclude", "x-codex-exclude-stream-fields":
		return transport == codexHeaderHTTP || transport == codexHeaderWebSocket
	case "session_id":
		// 只在旧版 compact 中保留下划线形式的会话头。
		return transport == codexHeaderLegacyCompact
	}
	return isCodexConditionalRequestHeader(name)
}

// 完成最终鉴权后再处理安装标识，避免未认证请求携带该标识。
func projectCodexOutboundHeaders(h http.Header, transport codexHeaderTransport, destination string) {
	normalizeCodexOutboundHeaders(h, transport)
	if strings.TrimSpace(h.Get("X-Codex-Installation-Id")) == "" ||
		!hasCodexOutboundAuthentication(h.Get("Authorization")) || !isTrustedCodexInstallationDestination(destination) {
		deleteHeaderAllForms(h, "X-Codex-Installation-Id")
	}
}

func hasCodexOutboundAuthentication(authorization string) bool {
	scheme, credential, ok := strings.Cut(strings.TrimSpace(authorization), " ")
	credential = strings.TrimSpace(credential)
	return ok && credential != "" && !strings.ContainsAny(credential, " \t\r\n") &&
		(strings.EqualFold(scheme, "Bearer") || strings.EqualFold(scheme, "AgentAssertion"))
}

// 握手前可能尚未签发凭据，真正拨号时还要再次校验。
func prepareCodexWebSocketHeaders(h http.Header, destination string) {
	normalizeCodexOutboundHeaders(h, codexHeaderWebSocket)
	if strings.TrimSpace(h.Get("X-Codex-Installation-Id")) == "" || !isTrustedCodexInstallationDestination(destination) {
		deleteHeaderAllForms(h, "X-Codex-Installation-Id")
	}
}

func normalizeCodexOutboundHeaders(h http.Header, transport codexHeaderTransport) {
	if h == nil || !codexIdentityEnforcement.Load() {
		return
	}
	for key := range h {
		lower := strings.ToLower(key)
		if !codexOutboundHeaderAllowed(lower, transport) {
			delete(h, key)
			continue
		}
		canonical := http.CanonicalHeaderKey(lower)
		if key == canonical {
			continue
		}
		if _, exists := h[canonical]; !exists {
			// 优先采用标准拼写；非标准别名按固定顺序归一，避免大小写重复。
			selected := key
			for candidate := range h {
				if candidate < selected && strings.EqualFold(candidate, key) {
					selected = candidate
				}
			}
			h[canonical] = h[selected]
		}
		delete(h, key)
	}
	if transport == codexHeaderHTTP || transport == codexHeaderWebSocket {
		// 显式传空表示覆盖默认值，不能按缺失处理。
		if _, exists := h["X-Codex-Exclude"]; !exists {
			h.Set("X-Codex-Exclude", "tools,usage.attribution")
		}
		if _, exists := h["X-Codex-Exclude-Stream-Fields"]; !exists {
			h.Set("X-Codex-Exclude-Stream-Fields", "delta.sequence_number,reasoning.added.encrypted_content")
		}
	}
	// 只保留上游签发且允许转发的基础设施 Cookie。
	if cookie := filterOpenAICodexInfrastructureCookies(h.Get("Cookie")); cookie != "" {
		h.Set("Cookie", cookie)
	} else {
		h.Del("Cookie")
	}
	identity := resolveCodexOutboundIdentity(h.Get("User-Agent"))
	h.Set("User-Agent", identity.userAgent)
	h.Set("Originator", identity.originator)
	h.Set("Version", identity.version)
	switch transport {
	case codexHeaderHTTP:
		h.Set("Accept", "text/event-stream")
		h.Set("Content-Type", "application/json")
	case codexHeaderLegacyCompact:
		h.Set("Accept", "application/json")
		h.Set("Content-Type", "application/json")
	case codexHeaderWebSocket:
		h.Set("OpenAI-Beta", openAIWSBetaV2Value)
	}
	if session := strings.TrimSpace(h.Get("session-id")); session != "" && strings.TrimSpace(h.Get("thread-id")) == "" {
		h.Set("thread-id", session)
	}
}
