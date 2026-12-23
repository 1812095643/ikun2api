//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKeyGroupRecommendations(t *testing.T) {
	ctx := t.Context()
	settings := NewSettingService(newStubSettingRepo(), nil)
	available := []Group{{ID: 1, Status: StatusActive}, {ID: 2, Status: StatusActive}, {ID: 3, Status: "inactive"}}
	all := append(available, Group{ID: 4, Status: StatusActive, IsExclusive: true})
	empty, err := settings.GetKeyGroupRecommendations(ctx)
	require.NoError(t, err)
	require.Empty(t, empty)
	items := []KeyGroupRecommendation{
		{Label: "  日常 ⚡ ", Description: " 优先选择标准组 ", Color: "#1122aa", Enabled: true, GroupIDs: []int64{4, 3, 2, 1}},
		{Label: "已关", GroupIDs: []int64{1}},
		{Label: "专属", Enabled: true, GroupIDs: []int64{4}},
		{Label: "备用", Enabled: true, GroupIDs: []int64{1}},
	}
	require.NoError(t, settings.SetKeyGroupRecommendations(ctx, items, all))
	stored, err := settings.GetKeyGroupRecommendations(ctx)
	require.NoError(t, err)
	visible := VisibleKeyGroupRecommendations(stored, available)
	require.Len(t, visible, 2)
	require.Equal(t, KeyGroupRecommendation{Label: "日常 ⚡", Description: "优先选择标准组", Color: "#1122aa", Enabled: true, GroupIDs: []int64{2, 1}}, visible[0])
	require.Equal(t, "备用", visible[1].Label)
	require.Equal(t, []int64{4, 3, 2, 1}, stored[0].GroupIDs)
	require.Empty(t, VisibleKeyGroupRecommendations(stored, nil))
	for _, invalid := range [][]KeyGroupRecommendation{
		nil,
		{{Label: " ", GroupIDs: []int64{1}}},
		{{Label: "A", GroupIDs: []int64{1}}, {Label: "a ", GroupIDs: []int64{2}}},
		{{Label: "A", GroupIDs: []int64{1, 1}}},
		{{Label: "A", GroupIDs: []int64{5}}},
		{{Label: "A", GroupIDs: []int64{}}},
		{{Label: "A", GroupIDs: []int64{1}, Color: "red;display:none"}},
	} {
		require.Error(t, settings.SetKeyGroupRecommendations(ctx, invalid, all))
	}
	current, err := settings.GetKeyGroupRecommendations(ctx)
	require.NoError(t, err)
	require.Equal(t, stored, current)
	require.NoError(t, settings.SetKeyGroupRecommendations(ctx, []KeyGroupRecommendation{}, all))
	empty, err = settings.GetKeyGroupRecommendations(ctx)
	require.NoError(t, err)
	require.Empty(t, empty)
}
