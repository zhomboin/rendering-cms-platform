package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"rendering-cms-platform/backend/internal/database/dbgen"
)

type codeIssueQueries interface {
	GetLatestLoginEmailCode(context.Context, string) (dbgen.LoginEmailCode, error)
	CountRecentLoginEmailCodes(context.Context, dbgen.CountRecentLoginEmailCodesParams) (int64, error)
	ExpireLoginEmailCodes(context.Context, string) error
	CreateLoginEmailCode(context.Context, dbgen.CreateLoginEmailCodeParams) (dbgen.LoginEmailCode, error)
}

type emailCodeDatabase struct {
	*dbgen.Queries
	pool *pgxpool.Pool
}

func NewEmailCodeStore(pool *pgxpool.Pool) EmailCodeStore {
	return emailCodeDatabase{Queries: dbgen.New(pool), pool: pool}
}

// 同一账户只允许一个发码事务，邮件投递失败时事务回滚，原验证码仍可用。
func (s emailCodeDatabase) withIssueLock(ctx context.Context, id pgtype.UUID, issue func(codeIssueQueries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.Queries.WithTx(tx)
		if _, err := q.LockLoginCodeUser(ctx, id); err != nil {
			var dbErr *pgconn.PgError
			if errors.As(err, &dbErr) && dbErr.Code == "55P03" {
				return &mfaDispatchError{status: http.StatusTooManyRequests, message: "验证码正在发送，请稍后再试"}
			}
			return err
		}
		return issue(q)
	})
}
