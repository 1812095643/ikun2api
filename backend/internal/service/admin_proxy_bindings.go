package service

import (
	"context"
	"errors"

	"github.com/MACOS-DO/sub4api/internal/pkg/adminaccess"
	infraerrors "github.com/MACOS-DO/sub4api/internal/pkg/errors"
)

type ProxyBindingChange struct {
	AccountID       int64  `json:"account_id" binding:"gt=0"`
	ExpectedProxyID *int64 `json:"expected_proxy_id" binding:"required,gte=0"`
}

type ProxyAccountBinder interface {
	ChangeProxyAccountBindings(context.Context, int64, string, []ProxyBindingChange) (*BulkUpdateAccountsResult, error)
}

var (
	ErrProxyBindingChanged     = errors.New("原绑定已变化，请刷新后重新选择")
	ErrProxyBindingUnavailable = errors.New("代理已停用、到期或移除")
	ErrProxyBindingInherited   = errors.New("请通过主账号修改继承的代理")
	ErrProxyBindingProtected   = errors.New("账号正在使用备用代理，请先处理当前接管状态")
	ErrProxyBindingWeb         = errors.New("请在 Web 账号编辑页验证并修改代理")
)

func (s *adminServiceImpl) ChangeProxyAccountBindings(ctx context.Context, proxyID int64, action string, changes []ProxyBindingChange) (*BulkUpdateAccountsResult, error) {
	if adminaccess.RestrictedFromContext(ctx) != nil {
		return nil, infraerrors.Forbidden("PROXY_BINDINGS_NOT_ALLOWED", "当前管理密钥不能批量修改代理绑定")
	}
	if proxyID <= 0 || (action != "bind" && action != "unbind") || len(changes) == 0 || len(changes) > 200 {
		return nil, infraerrors.BadRequest("INVALID_PROXY_BINDINGS", "每批请选择 1 至 200 个账号")
	}
	seen := make(map[int64]bool, len(changes))
	for _, change := range changes {
		if change.AccountID <= 0 || seen[change.AccountID] || change.ExpectedProxyID == nil || *change.ExpectedProxyID < 0 || (action == "unbind" && *change.ExpectedProxyID != proxyID) {
			return nil, infraerrors.BadRequest("INVALID_PROXY_BINDINGS", "请按列表中最新的代理绑定提交，且每个账号只选一次")
		}
		seen[change.AccountID] = true
	}
	repo, ok := s.accountRepo.(interface {
		ChangeProxyBindingIfCurrent(context.Context, int64, int64, int64, bool) error
	})
	if !ok {
		return nil, infraerrors.ServiceUnavailable("PROXY_BINDINGS_UNAVAILABLE", "暂时无法修改代理绑定")
	}
	out := &BulkUpdateAccountsResult{Results: make([]BulkUpdateAccountResult, 0, len(changes)), SuccessIDs: []int64{}, FailedIDs: []int64{}}
	for _, change := range changes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		err := repo.ChangeProxyBindingIfCurrent(ctx, change.AccountID, *change.ExpectedProxyID, proxyID, action == "unbind")
		item := BulkUpdateAccountResult{AccountID: change.AccountID, Success: err == nil}
		if err == nil {
			out.Success++
			out.SuccessIDs = append(out.SuccessIDs, change.AccountID)
		} else {
			out.Failed++
			out.FailedIDs = append(out.FailedIDs, change.AccountID)
			item.Error = "代理绑定未保存，请刷新后重试"
			for _, reason := range []error{ErrProxyBindingChanged, ErrProxyBindingUnavailable, ErrProxyBindingInherited, ErrProxyBindingProtected, ErrProxyBindingWeb} {
				if errors.Is(err, reason) {
					item.Error = reason.Error()
					break
				}
			}
		}
		out.Results = append(out.Results, item)
	}
	return out, nil
}
