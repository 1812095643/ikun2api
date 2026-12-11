//go:build integration

package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProxyBindingsConcurrentAdminsAndShadows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	repo := newAccountRepositoryWithSQL(integrationEntClient, integrationDB, nil)
	proxies := newProxyRepositoryWithSQL(integrationEntClient, integrationDB)
	var targets []int64
	for _, name := range []string{"original", "a", "b", "offline"} {
		item := &service.Proxy{Name: "binding-" + name, Protocol: "http", Host: "127.0.0.1", Port: 8080, Status: service.StatusActive}
		if name == "offline" {
			item.Status = "inactive"
		}
		require.NoError(t, proxies.Create(ctx, item))
		targets = append(targets, item.ID)
		t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM proxies WHERE id=$1", item.ID) })
	}
	parent := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "binding-parent", Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, ProxyID: &targets[0], Extra: map[string]any{"keep": "parent"}})
	t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM accounts WHERE id=$1", parent.ID) })
	child := mustCreateAccount(t, integrationEntClient, &service.Account{Name: "binding-child", Platform: service.PlatformOpenAI, Type: service.AccountTypeOAuth, ParentAccountID: &parent.ID, QuotaDimension: service.QuotaDimensionSpark, ProxyID: &targets[0], Extra: map[string]any{"keep": "child"}})
	t.Cleanup(func() { _, _ = integrationDB.Exec("DELETE FROM accounts WHERE id=$1", child.ID) })
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, target := range targets[1:3] {
		go func() { <-start; done <- repo.ChangeProxyBindingIfCurrent(ctx, parent.ID, targets[0], target, false) }()
	}
	close(start)
	conflicts := 0
	for range 2 {
		err := <-done
		if errors.Is(err, service.ErrProxyBindingChanged) {
			conflicts++
		} else {
			require.NoError(t, err)
		}
	}
	require.Equal(t, 1, conflicts)
	read := func(id int64) *service.Account {
		t.Helper()
		a, err := repo.GetByID(ctx, id)
		require.NoError(t, err)
		return a
	}
	winning := read(parent.ID)
	require.NotNil(t, winning.ProxyID)
	require.Equal(t, winning.ProxyID, read(child.ID).ProxyID)
	require.Equal(t, "child", read(child.ID).Extra["keep"])
	require.ErrorIs(t, repo.ChangeProxyBindingIfCurrent(ctx, child.ID, *winning.ProxyID, targets[0], false), service.ErrProxyBindingInherited)
	require.ErrorIs(t, repo.ChangeProxyBindingIfCurrent(ctx, parent.ID, *winning.ProxyID, targets[3], false), service.ErrProxyBindingUnavailable)
	require.ErrorIs(t, repo.ChangeProxyBindingIfCurrent(ctx, parent.ID, targets[0], targets[0], true), service.ErrProxyBindingChanged)
	require.NoError(t, repo.ChangeProxyBindingIfCurrent(ctx, parent.ID, *winning.ProxyID, *winning.ProxyID, true))
	require.Nil(t, read(parent.ID).ProxyID)
	require.Nil(t, read(child.ID).ProxyID)
}
