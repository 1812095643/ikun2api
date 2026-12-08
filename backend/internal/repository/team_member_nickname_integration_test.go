//go:build integration

package repository

import (
	"context"
	"fmt"
	"testing"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestTeamMemberNicknamesStayInTeam(t *testing.T) {
	ctx := context.Background()
	makeUser := func(name string) int64 {
		var id int64
		err := integrationDB.QueryRowContext(ctx,
			`INSERT INTO users (email, username, password_hash) VALUES ($1, $2, 'fixture') RETURNING id`,
			fmt.Sprintf("team-nickname-%s@example.test", name), name).Scan(&id)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM users WHERE id=$1", id) })
		return id
	}
	owner, admin, member, outsider := makeUser("owner"), makeUser("admin"), makeUser("member"), makeUser("outsider")
	makeTeam := func(name string, ownerID int64) int64 {
		var id int64
		err := integrationDB.QueryRowContext(ctx, `INSERT INTO teams (name, owner_user_id) VALUES ($1,$2) RETURNING id`, name, ownerID).Scan(&id)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = integrationDB.ExecContext(ctx, "DELETE FROM teams WHERE id=$1", id) })
		return id
	}
	team := makeTeam("Nickname team A", owner)
	other := makeTeam("Nickname team B", outsider)
	_, err := integrationDB.ExecContext(ctx, `INSERT INTO team_members (team_id,user_id,role) VALUES
		($1,$2,'owner'), ($1,$3,'admin'), ($1,$4,'member'), ($5,$6,'owner'), ($5,$4,'member')`,
		team, owner, admin, member, other, outsider)
	require.NoError(t, err)
	svc := service.NewTeamService(NewTeamRepository(integrationDB), nil, nil)
	name := "  张三  "
	req := service.UpdateTeamMemberRequest{Nickname: &name}
	_, err = svc.UpdateMember(ctx, team, admin, member, req)
	require.ErrorIs(t, err, service.ErrTeamForbidden)
	_, err = svc.UpdateMember(ctx, team, outsider, member, req)
	require.ErrorIs(t, err, service.ErrTeamNotMember)
	_, err = svc.UpdateMember(ctx, team, owner, outsider, req)
	require.ErrorIs(t, err, service.ErrTeamNotMember)
	updated, err := svc.UpdateMember(ctx, team, owner, member, req)
	require.NoError(t, err)
	require.Equal(t, "张三", updated.Nickname)
	peers, err := svc.ListMembers(ctx, team, admin)
	require.NoError(t, err)
	require.Equal(t, "张三", peers[2].Nickname)
	peers, err = svc.ListMembers(ctx, team, member)
	require.NoError(t, err)
	require.Equal(t, "张三", peers[2].Nickname)
	require.Empty(t, peers[0].Email)
	peers, err = svc.ListMembers(ctx, other, member)
	require.NoError(t, err)
	require.Empty(t, peers[1].Nickname)
	peers, err = svc.AdminListMembers(ctx, team)
	require.NoError(t, err)
	require.Empty(t, peers[2].Nickname)
	detail, err := svc.AdminGetTeamDetail(ctx, team)
	require.NoError(t, err)
	require.Empty(t, detail.Members[2].Nickname)
	quota := 2.0
	updated, err = svc.UpdateMember(ctx, team, admin, member, service.UpdateTeamMemberRequest{QuotaLimit: &quota})
	require.NoError(t, err)
	require.Equal(t, "张三", updated.Nickname)
	empty := ""
	updated, err = svc.UpdateMember(ctx, team, owner, member, service.UpdateTeamMemberRequest{Nickname: &empty})
	require.NoError(t, err)
	require.Empty(t, updated.Nickname)
}
