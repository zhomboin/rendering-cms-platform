package auth

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"rendering-cms-platform/backend/internal/database/dbgen"
	"rendering-cms-platform/backend/internal/testutil"
)

type blockingCodeSender struct {
	started chan struct{}
	release chan struct{}
}

func (s blockingCodeSender) SendLoginCode(ctx context.Context, _ string, _ string, _ time.Duration) error {
	close(s.started)
	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestMFAIssueTransaction(t *testing.T) {
	pool := testutil.Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	user := UserRecord{UserID: testMFAUserID, Email: "mfa@example.invalid"}
	testutil.Exec(t, pool, "insert into users(user_id,email,name,password_hash) values ($1,$2,'测试','unused')", user.UserID, user.Email)
	testutil.Exec(t, pool, `insert into login_email_codes(user_id,email,code_hash,expires_at,created_at)
		values ($1,$2,'previous',now()+interval '8 minutes',now()-interval '2 minutes')`, user.UserID, user.Email)
	store := NewEmailCodeStore(pool)
	q := dbgen.New(pool)
	previous, err := q.GetLatestLoginEmailCode(ctx, user.Email)
	if err != nil {
		t.Fatal(err)
	}

	svc := newLoginService(LoginDeps{Secret: testMFASecret, Codes: store, Sender: &emailSenderStub{err: errBoom}})
	if err := svc.issueLoginCode(ctx, user, false); err == nil {
		t.Fatal("发送失败应回滚")
	}
	current, err := q.GetLatestLoginEmailCode(ctx, user.Email)
	if err != nil || current.CodeID != previous.CodeID || current.UsedAt.Valid {
		t.Fatalf("发送失败后原码状态不正确: %v", err)
	}

	sender := blockingCodeSender{started: make(chan struct{}), release: make(chan struct{})}
	svc.sender = sender
	done := make(chan error, 1)
	go func() { done <- svc.issueLoginCode(ctx, user, false) }()
	select {
	case <-sender.started:
	case err := <-done:
		t.Fatalf("邮件投递未执行: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := newLoginService(LoginDeps{Secret: testMFASecret, Codes: NewEmailCodeStore(pool), Sender: &emailSenderStub{}})
	var limit *mfaDispatchError
	busyErr := other.issueLoginCode(ctx, user, true)
	close(sender.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !errors.As(busyErr, &limit) || limit.status != http.StatusTooManyRequests {
		t.Fatalf("并发发码错误: %v", busyErr)
	}

	current, err = q.GetLatestLoginEmailCode(ctx, user.Email)
	if err != nil || current.CodeID == previous.CodeID || current.UsedAt.Valid {
		t.Fatalf("新码未激活: %v", err)
	}
	if rows, err := q.ClaimLoginEmailCode(ctx, current.CodeID); err != nil || rows != 1 {
		t.Fatalf("新码使用失败: %v", err)
	}
	if rows, err := q.ClaimLoginEmailCode(ctx, previous.CodeID); err != nil || rows != 0 {
		t.Fatalf("旧码可再次使用: %v", err)
	}
	current, err = q.GetLatestLoginEmailCode(ctx, user.Email)
	if err != nil || !current.UsedAt.Valid || current.CodeID == previous.CodeID {
		t.Fatalf("读取最新验证码返回了旧码: %v", err)
	}
	if err := svc.issueLoginCode(ctx, user, true); !errors.As(err, &limit) || limit.status != http.StatusTooManyRequests {
		t.Fatalf("新码用后仍应遵守重发间隔: %v", err)
	}
	count, err := q.CountRecentLoginEmailCodes(ctx, dbgen.CountRecentLoginEmailCodesParams{Email: user.Email, CreatedAt: pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true}})
	if err != nil || count != 2 {
		t.Fatalf("成功发码数=%d: %v", count, err)
	}
}
