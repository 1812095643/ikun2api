package dto

import (
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestGroupMapperReturnsClientAccessRestrictions(t *testing.T) {
	group := &service.Group{Platform: service.PlatformAnthropic, BridgeRequired: true, ClaudeCodeOnly: true, AllowClaudeDesktop: true}
	public := marshalToMap(t, GroupFromService(group).Localized("zh"))
	require.Equal(t, true, public["bridge_required"])
	require.Equal(t, true, public["claude_code_only"])
	require.Equal(t, true, public["allow_claude_desktop"])

	admin := marshalToMap(t, GroupFromServiceAdmin(group))
	require.Equal(t, true, admin["bridge_required"])
	group.BridgeRequired = false
	require.Equal(t, false, marshalToMap(t, GroupFromService(group))["bridge_required"])
}
