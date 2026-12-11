package repository

import (
	"context"
	"time"

	dbent "github.com/MACOS-DO/sub4api/ent"
	dbaccount "github.com/MACOS-DO/sub4api/ent/account"
	dbproxy "github.com/MACOS-DO/sub4api/ent/proxy"
	"github.com/MACOS-DO/sub4api/internal/service"
)

// 每个主账号独立提交。检查原代理、主从关系、更新绑定及通知调度在同一事务中完成。
func (r *accountRepository) ChangeProxyBindingIfCurrent(ctx context.Context, accountID, expected, proxyID int64, unbind bool) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	proxy, err := tx.Proxy.Query().Where(dbproxy.IDEQ(proxyID), dbproxy.DeletedAtIsNil()).
		Select(dbproxy.FieldID, dbproxy.FieldStatus, dbproxy.FieldExpiresAt).ForShare().Only(ctx)
	if dbent.IsNotFound(err) {
		return service.ErrProxyBindingUnavailable
	}
	if err != nil {
		return err
	}
	if !unbind && (proxy.Status != service.StatusActive || proxy.ExpiresAt != nil && !proxy.ExpiresAt.After(time.Now())) {
		return service.ErrProxyBindingUnavailable
	}
	account, err := tx.Account.Query().Where(dbaccount.IDEQ(accountID), dbaccount.DeletedAtIsNil()).
		Select(dbaccount.FieldID, dbaccount.FieldProxyID, dbaccount.FieldParentAccountID, dbaccount.FieldProxyFallbackOriginID, dbaccount.FieldPlatform, dbaccount.FieldType).ForUpdate().Only(ctx)
	if dbent.IsNotFound(err) {
		return service.ErrProxyBindingChanged
	}
	if err != nil {
		return err
	}
	if account.ParentAccountID != nil {
		return service.ErrProxyBindingInherited
	}
	if account.Platform == service.PlatformAnthropic && account.Type == service.AccountTypeWeb {
		return service.ErrProxyBindingWeb
	}
	if account.ProxyFallbackOriginID != nil {
		return service.ErrProxyBindingProtected
	}
	current := int64(0)
	if account.ProxyID != nil {
		current = *account.ProxyID
	}
	target := proxyID
	if unbind {
		target = 0
	}
	if current == target {
		return tx.Commit()
	}
	if current != expected {
		return service.ErrProxyBindingChanged
	}
	children, err := tx.Account.Query().Where(dbaccount.ParentAccountIDEQ(accountID), dbaccount.DeletedAtIsNil()).
		Select(dbaccount.FieldID, dbaccount.FieldProxyFallbackOriginID).Order(dbaccount.ByID()).ForUpdate().All(ctx)
	if err != nil {
		return err
	}
	ids := []int64{accountID}
	for _, child := range children {
		if child.ProxyFallbackOriginID != nil {
			return service.ErrProxyBindingProtected
		}
		ids = append(ids, child.ID)
	}
	changed, err := r.BulkUpdate(dbent.NewTxContext(ctx, tx), ids, service.AccountBulkUpdate{
		ProxyID: &target, Extra: map[string]any{service.UpstreamBillingProbeExtraKey: nil},
	})
	if err != nil {
		return err
	}
	if changed != int64(len(ids)) {
		return service.ErrProxyBindingChanged
	}
	return tx.Commit()
}
