//go:build unit

package service

import (
	"context"
	"testing"
	"time"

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
