package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/google/uuid"
)

const creditTool = "admin_user_balance_adjust"

var creditMethods = []string{"赠送", "充值", "跑付"}

func creditSource(method string) string {
	switch method {
	case "赠送":
		return "gift"
	case "充值":
		return "manual"
	case "跑付":
		return "on_account"
	}
	return ""
}

func creditAmount(args map[string]any) (int64, string, error) {
	id, _ := args["id"].(float64)
	body, _ := args["body"].(map[string]any)
	amount, _ := body["balance"].(float64)
	value, err := service.ValidateReceivableAmount(strconv.FormatFloat(amount, 'f', -1, 64))
	if err != nil || id < 1 || id != float64(int64(id)) || body["operation"] != "add" || len(body) != 2 {
		return 0, "", ErrInput
	}
	return int64(id), value.String(), nil
}

// 模型只提出用户与金额，不允许把赠送、充值或跑付作为调用参数，避免自行决定财务口径。
func (r *Runtime) askCreditMethod(ctx context.Context, l lease, call *toolCall) error {
	id, amount, err := creditAmount(call.Arguments)
	if err != nil || l.session.binding != "" || l.session.UserID == id {
		return ErrInput
	}
	identity, label, _, err := service.AssistantCreditRecipient(ctx, r.db, id, false)
	if err != nil {
		return ErrInput
	}
	question := fmt.Sprintf("给用户 #%d（%s）增加 $%s，按哪种方式入账？", id, label, amount)
	l.questionOptions = creditMethods
	l.creditChoice = true
	return r.store.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO credit_requests(task,agent,user_id,amount,identity_hash) VALUES(?,?,?,?,?) ON CONFLICT(task) DO NOTHING`,
			l.task, l.agent, id, amount, identity)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return recordFinish(ctx, tx, l, "review_required", "本任务已有加款申请，未重复执行。请核对原回执。", "", nowMS())
		}
		if err = saveReceipt(ctx, tx, l, toolEvent{TaskID: l.task, Agent: l.agent, Actor: l.session.UserID, Invocation: call.ID, Name: "ask_admin", Success: true,
			Params: map[string]any{"user_id": id, "amount": amount, "options": creditMethods}, Result: json.RawMessage(`{"status":"等待选择入账方式，尚未加款"}`)}); err != nil {
			return err
		}
		return recordFinish(ctx, tx, l, "waiting_input", "请选择入账方式", question, nowMS())
	})
}

func chooseCreditMethod(ctx context.Context, tx *sql.Tx, session Session, task, agent, text, permission string) error {
	var pending bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM credit_requests WHERE task=? AND agent=? AND method='' AND approval='')`, task, agent).Scan(&pending); err != nil || !pending {
		return err
	}
	text = strings.TrimSpace(text)
	if session.binding != "" || creditSource(text) == "" || (permission != "confirm" && permission != "full") {
		return ErrInput
	}
	_, err := tx.ExecContext(ctx, "UPDATE credit_requests SET method=? WHERE task=? AND agent=? AND method=''", text, task, agent)
	return err
}

// 选择后直接进入后端确认流程，避免模型在两个回合之间改变用户、金额或入账方式。
func (r *Runtime) continueCredit(ctx context.Context, l lease) (bool, error) {
	var id int64
	var amount float64
	err := r.store.db.QueryRowContext(ctx, `SELECT user_id,amount FROM credit_requests
		WHERE task=? AND agent=? AND method<>'' AND approval=''`, l.task, l.agent).Scan(&id, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	spec, ok := agenttools.Find(creditTool)
	if !ok || !r.available(spec, l.cfg.Permission) || l.session.binding != "" {
		return true, ErrTool
	}
	grant, err := r.issueGrant(ctx, l, []string{creditTool}, time.Now())
	if err != nil {
		return true, err
	}
	defer func() {
		end, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = r.ledger.RevokeIssuedGrant(end, l.task, l.agent, grant, time.Now())
	}()
	args := map[string]any{"id": float64(id), "body": map[string]any{"balance": amount, "operation": "add"}, "idempotency_key": uuid.NewString()}
	return true, r.requestReview(ctx, l, grant, spec, args)
}

func (r *Runtime) previewCredit(ctx context.Context, l lease, card *Review, args map[string]any) (service.AssistantCredit, error) {
	var plan service.AssistantCredit
	id, amount, err := creditAmount(args)
	if err != nil || l.session.binding != "" || id == l.session.UserID {
		return plan, ErrTool
	}
	var method string
	err = r.store.db.QueryRowContext(ctx, `SELECT method,identity_hash FROM credit_requests
		WHERE task=? AND agent=? AND user_id=? AND amount=? AND approval=''`, l.task, l.agent, id, amount).Scan(&method, &plan.Identity)
	plan.UserID, plan.Amount, plan.Source = id, amount, creditSource(method)
	if err != nil || plan.Source == "" {
		return plan, ErrTool
	}
	identity, label, balance, err := service.AssistantCreditRecipient(ctx, r.db, id, false)
	if err != nil || identity != plan.Identity {
		return plan, ErrInput
	}
	card.Title = "确认增加用户余额 · " + method
	card.Preview = map[string]any{"收款用户": fmt.Sprintf("#%d · %s", id, label), "入账方式": method, "增加额度": "$" + amount, "当前余额（预览）": "$" + balance,
		"影响": map[string]string{"赠送": "只增加可用余额，不作为普通充值返利。", "充值": "按后台普通充值入账，沿用本站充值返利规则。", "跑付": "增加可用余额，同时新增等额应收欠款。"}[method]}
	return plan, nil
}

func approvedCredit(ctx context.Context, l lease, args map[string]any, version []byte, op string) (context.Context, any, error) {
	var plan service.AssistantCredit
	id, amount, err := creditAmount(args)
	if err != nil || !validID(op) || l.session.binding != "" || id == l.session.UserID || json.Unmarshal(version, &plan) != nil ||
		plan.UserID != id || plan.Amount != amount || plan.Identity == "" || (plan.Source != "gift" && plan.Source != "manual" && plan.Source != "on_account") {
		return ctx, nil, ErrConflict
	}
	body := map[string]any{"operation": "add", "balance": args["body"].(map[string]any)["balance"], "gift": plan.Source == "gift", "on_account": plan.Source == "on_account",
		"operation_key": op, "notes": fmt.Sprintf("AI 助理 %s · 管理员 #%d · 操作 %s", l.agent, l.session.UserID, op)}
	return service.WithExpectedCredit(ctx, plan), body, nil
}
