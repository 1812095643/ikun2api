package repository

import (
	"context"
	"database/sql"
	"github.com/google/uuid"
)

// 只返回流水归属编号。与普通密钥生命周期隔离，重复调用不改写历史行。
func (r *apiKeyRepository) WebChatAttribution(ctx context.Context, userID, groupID int64, funding string) (int64, error) {
	const find = `SELECT id FROM api_keys WHERE purpose='web_chat' AND user_id=$1 AND group_id=$2 AND funding_source=$3`
	const create = `INSERT INTO api_keys(user_id,group_id,funding_source,key,name,status,purpose,deleted_at)
        VALUES($1,$2,$3,$4,'网页对话','web_chat','web_chat',NOW()) ON CONFLICT (user_id,group_id,funding_source) WHERE purpose='web_chat' DO NOTHING RETURNING id`
	args := []any{userID, groupID, funding}
	// 并发插入冲突时必须在新的语句快照中读取胜者。
	for _, q := range []string{find, create, find} {
		params := args
		if q == create {
			params = append(args, "internal:chat:"+uuid.NewString())
		}
		rows, err := r.sql.QueryContext(ctx, q, params...)
		if err != nil {
			return 0, err
		}
		if rows.Next() {
			var id int64
			err = rows.Scan(&id)
			rows.Close()
			return id, err
		}
		rows.Close()
		if err = rows.Err(); err != nil {
			return 0, err
		}
	}
	return 0, sql.ErrNoRows
}
