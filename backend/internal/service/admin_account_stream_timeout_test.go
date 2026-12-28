//go:build unit

package service

import (
	"context"
	"maps"
	"net/http"
	"testing"
	"time"

	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestAdminAccountStreamTimeoutRejectsBeforePersistence(t *testing.T) {
	// No repository is supplied: every malformed request must fail before any
	// lookup or persistence call, including the JSONB merge and bulk paths.
	svc := &adminServiceImpl{}
	for _, extra := range []map[string]any{
		{accountStreamTimeoutEnabledKey: "false"},
		{accountStreamTimeoutEnabledKey: false, accountStreamTimeoutSecondsKey: 0},
		{accountStreamTimeoutSecondsKey: 180.5},
	} {
		_, err := svc.CreateAccount(context.Background(), &CreateAccountInput{Extra: extra})
		require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
		_, err = svc.UpdateAccount(context.Background(), 1, &UpdateAccountInput{Extra: extra})
		require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
		err = svc.UpdateAccountExtra(context.Background(), 1, extra)
		require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
		_, err = svc.BulkUpdateAccounts(context.Background(), &BulkUpdateAccountsInput{AccountIDs: []int64{1}, Extra: extra})
		require.Equal(t, http.StatusBadRequest, infraerrors.Code(err))
	}
}

func TestAdminAccountStreamTimeoutRetainsDurationAndResetsInheritance(t *testing.T) {
	repo := &longContextBillingRepoStub{}
	svc := &adminServiceImpl{accountRepo: repo}
	account, err := svc.CreateAccount(context.Background(), &CreateAccountInput{
		Name: "timeout-account", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "test"}, SkipDefaultGroupBind: true,
		Extra: map[string]any{accountStreamTimeoutEnabledKey: false, accountStreamTimeoutSecondsKey: 240, "unrelated": "kept"},
	})
	require.NoError(t, err)
	require.Zero(t, account.streamDataInterval(nil, 5*time.Minute))
	account, err = svc.UpdateAccount(context.Background(), account.ID, &UpdateAccountInput{Name: "renamed"})
	require.NoError(t, err)
	require.Equal(t, 240, account.Extra[accountStreamTimeoutSecondsKey])
	require.Equal(t, false, account.Extra[accountStreamTimeoutEnabledKey])
	extra := maps.Clone(account.Extra)
	extra[accountStreamTimeoutEnabledKey] = true
	account, err = svc.UpdateAccount(context.Background(), account.ID, &UpdateAccountInput{Extra: extra})
	require.NoError(t, err)
	require.Equal(t, 240*time.Second, account.streamDataInterval(nil, 0))
	require.Equal(t, "kept", account.Extra["unrelated"])
	extra = maps.Clone(account.Extra)
	delete(extra, accountStreamTimeoutEnabledKey)
	delete(extra, accountStreamTimeoutSecondsKey)
	account, err = svc.UpdateAccount(context.Background(), account.ID, &UpdateAccountInput{Extra: extra})
	require.NoError(t, err)
	require.Zero(t, account.streamDataInterval(nil, 0))
	require.Equal(t, 5*time.Minute, account.streamDataInterval(nil, 5*time.Minute))
	require.Equal(t, "kept", account.Extra["unrelated"])
}
