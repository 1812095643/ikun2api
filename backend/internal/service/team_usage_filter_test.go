//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type teamUsageFilterTestRepo struct {
	TeamRepository
	calls int
	scope *int64
}

func (*teamUsageFilterTestRepo) GetTeamByID(_ context.Context, id int64) (*Team, error) {
	return &Team{ID: id}, nil
}

func (*teamUsageFilterTestRepo) GetMember(_ context.Context, teamID, userID int64) (*TeamMember, error) {
	if teamID != 1 || userID < 10 || userID > 12 {
		return nil, ErrTeamNotMember
	}
	member := &TeamMember{TeamID: teamID, UserID: userID, Role: TeamRoleMember, Status: TeamMemberStatusActive}
	if userID == 10 {
		member.Role = TeamRoleOwner
	}
	if userID == 12 {
		member.Status = TeamMemberStatusSuspended
	}
	return member, nil
}

func (r *teamUsageFilterTestRepo) GetTeamUsageSummary(_ context.Context, teamID int64, _, _ time.Time, onlyUserID *int64) (*TeamUsageSummary, error) {
	r.calls++
	r.scope = onlyUserID
	return &TeamUsageSummary{TeamID: teamID}, nil
}

func TestTeamUsageSummaryMemberFilterScope(t *testing.T) {
	owner, member, removed := int64(10), int64(11), int64(99)
	for _, tt := range []struct {
		name      string
		actor     int64
		requested *int64
		expected  *int64
		err       error
	}{
		{name: "团队所有者查看全队", actor: owner},
		{name: "团队所有者筛选本队成员", actor: owner, requested: &member, expected: &member},
		{name: "团队所有者不能筛选非本队成员", actor: owner, requested: &removed, err: ErrTeamNotMember},
		{name: "普通成员默认只看自己", actor: member, expected: &member},
		{name: "普通成员不能筛选他人", actor: member, requested: &owner, err: ErrTeamForbidden},
		{name: "暂停的成员不能读取用量", actor: 12, requested: &member, err: ErrTeamNotMember},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &teamUsageFilterTestRepo{}
			svc := &TeamService{teamRepo: repo}
			_, err := svc.GetTeamUsageSummary(context.Background(), 1, tt.actor, time.Time{}, time.Time{}, tt.requested)
			if tt.err != nil {
				require.ErrorIs(t, err, tt.err)
				require.Zero(t, repo.calls)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, repo.calls)
			require.Equal(t, tt.expected, repo.scope)
		})
	}
}

type teamKeyListScopeRepo struct {
	*apiKeyRepoStub
	teamKeysRepository
	keys      []APIKey
	scope     *int64
	allCalls  int
	listCalls int
}

func (r *teamKeyListScopeRepo) ListTeamKeys(_ context.Context, _ int64, onlyUser *int64, _ pagination.PaginationParams, _ APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	r.scope = onlyUser
	r.listCalls++
	return r.keys, &pagination.PaginationResult{Total: int64(len(r.keys))}, nil
}

func (r *teamKeyListScopeRepo) ListAllTeamKeys(_ context.Context, _ int64, onlyUser *int64, _ APIKeyListFilters) ([]APIKey, error) {
	r.scope = onlyUser
	r.allCalls++
	return r.keys, nil
}

func TestTeamKeyList_PreservesMemberScopeAndLoadsConcurrency(t *testing.T) {
	lastUse := time.Now()
	repo := &teamKeyListScopeRepo{keys: []APIKey{{ID: 41, UserID: 11, LastUsedAt: &lastUse}}}
	svc := &APIKeyService{
		apiKeyRepo: repo,
		teamRepo:   &teamUsageFilterTestRepo{},
		concurrencyService: NewConcurrencyService(&stubConcurrencyCacheForTest{
			apiKeyConcurrency: map[int64]int{41: 3},
		}),
	}
	actor := int64(11)
	keys, _, err := svc.ListTeamAPIKeys(context.Background(), 1, actor, pagination.PaginationParams{Page: 1, PageSize: 20}, APIKeyListFilters{})
	require.NoError(t, err)
	require.Equal(t, &actor, repo.scope)
	require.Len(t, keys, 1)
	require.Equal(t, 3, keys[0].CurrentConcurrency)
	require.Equal(t, &lastUse, keys[0].LastUsedAt)
}

func TestTeamKeyListSortCurrentConcurrencyBeforePagination(t *testing.T) {
	repo := &teamKeyListScopeRepo{keys: []APIKey{{ID: 41}, {ID: 42}, {ID: 43}}}
	svc := &APIKeyService{
		apiKeyRepo: repo,
		teamRepo:   &teamUsageFilterTestRepo{},
		concurrencyService: NewConcurrencyService(&stubConcurrencyCacheForTest{
			apiKeyConcurrency: map[int64]int{41: 3, 42: 9, 43: 6},
		}),
	}
	keys, result, err := svc.ListTeamAPIKeys(context.Background(), 1, 10, pagination.PaginationParams{
		Page: 1, PageSize: 2, SortBy: apiKeySortCurrentConcurrency, SortOrder: pagination.SortOrderDesc,
	}, APIKeyListFilters{})
	require.NoError(t, err)
	require.Equal(t, 1, repo.allCalls)
	require.Zero(t, repo.listCalls)
	require.Nil(t, repo.scope)
	require.Len(t, keys, 2)
	require.Equal(t, []int64{42, 43}, []int64{keys[0].ID, keys[1].ID})
	require.EqualValues(t, 3, result.Total)
}
