package service

import "context"

// ClaudeWebCredentialErrorRepository 防止旧请求的错误停用管理员刚更换凭据的账号。
type ClaudeWebCredentialErrorRepository interface {
	SetClaudeWebCredentialErrorIfMatch(context.Context, *Account, string) (bool, error)
}
