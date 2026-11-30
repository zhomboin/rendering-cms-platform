package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"rendering-cms-platform/backend/internal/database/dbgen"
)

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginResponse struct {
	Token        string    `json:"token"`
	RefreshToken string    `json:"refreshToken"`
	User         LoginUser `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type RefreshResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refreshToken"`
}

type LoginUser struct {
	UserID string `json:"userId"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

type UserRecord struct {
	UserID          string
	Email           string
	Name            string
	PasswordHash    string
	Role            string
	LastLoginIpHash string
}

type UserFinder interface {
	FindUserByEmail(ctx context.Context, email string) (UserRecord, error)
}

type LoginAttemptStore interface {
	ListRecentFailedLoginAttemptsByEmail(ctx context.Context, arg dbgen.ListRecentFailedLoginAttemptsByEmailParams) ([]pgtype.Timestamptz, error)
	ListRecentFailedLoginAttemptsByIP(ctx context.Context, arg dbgen.ListRecentFailedLoginAttemptsByIPParams) ([]pgtype.Timestamptz, error)
	CreateLoginAttempt(ctx context.Context, arg dbgen.CreateLoginAttemptParams) (dbgen.LoginAttempt, error)
	ListRecentLoginAttemptOutcomes(ctx context.Context, arg dbgen.ListRecentLoginAttemptOutcomesParams) ([]bool, error)
}

type DatabaseUserFinder struct {
	queries *dbgen.Queries
}

func NewDatabaseUserFinder(queries *dbgen.Queries) DatabaseUserFinder {
	return DatabaseUserFinder{queries: queries}
}

func (finder DatabaseUserFinder) FindUserByEmail(ctx context.Context, email string) (UserRecord, error) {
	user, err := finder.queries.GetUserByEmail(ctx, email)
	if err != nil {
		return UserRecord{}, err
	}

	return UserRecord{
		UserID:          user.UserID.String(),
		Email:           user.Email,
		Name:            user.Name,
		PasswordHash:    user.PasswordHash,
		Role:            string(user.Role),
		LastLoginIpHash: user.LastLoginIpHash.String,
	}, nil
}

func NewLoginHandler(deps LoginDeps) http.HandlerFunc {
	svc := newLoginService(deps)
	return func(w http.ResponseWriter, r *http.Request) {
		var request LoginRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeAuthError(w, http.StatusBadRequest, "请求体格式不正确")
			return
		}
		request.Email = strings.TrimSpace(strings.ToLower(request.Email))
		if request.Email == "" || request.Password == "" {
			writeAuthError(w, http.StatusBadRequest, "邮箱和密码不能为空")
			return
		}
		ipHash := ipHashFromRequest(r)

		if !svc.allowLoginAttempt(w, r, request.Email, ipHash) {
			return
		}

		user, err := svc.finder.FindUserByEmail(r.Context(), request.Email)
		if err != nil {
			_ = VerifyPassword(dummyPasswordHash, request.Password)
			recordLoginAttempt(r.Context(), svc.attempts, request.Email, ipHash, false, "invalid_credentials")
			writeAuthError(w, http.StatusUnauthorized, "邮箱或密码错误")
			return
		}
		if !VerifyPassword(user.PasswordHash, request.Password) {
			recordLoginAttempt(r.Context(), svc.attempts, request.Email, ipHash, false, "invalid_credentials")
			writeAuthError(w, http.StatusUnauthorized, "邮箱或密码错误")
			return
		}
		if user.Role != "admin" && user.Role != "editor" {
			recordLoginAttempt(r.Context(), svc.attempts, request.Email, ipHash, false, "forbidden_role")
			writeAuthError(w, http.StatusForbidden, "用户无后台访问权限")
			return
		}

		required, err := svc.mfaRequired(r.Context(), user, ipHash)
		if err != nil {
			writeAuthError(w, http.StatusInternalServerError, "登录安全检查失败")
			return
		}
		if required {
			svc.issueChallengeResponse(w, r, user)
			return
		}
		svc.completeLogin(w, r, user, ipHash)
	}
}

// completeLogin 完成无验证码路径的登录：签发令牌、记录成功并更新登录 IP 基线。
func (svc *loginService) completeLogin(w http.ResponseWriter, r *http.Request, user UserRecord, ipHash string) {
	tokens, err := IssueTokenPairWithClock(svc.secret, user.UserID, user.Role, svc.now)
	if err != nil {
		recordLoginAttempt(r.Context(), svc.attempts, user.Email, ipHash, false, "token_issue_failed")
		writeAuthError(w, http.StatusInternalServerError, "登录令牌生成失败")
		return
	}
	recordLoginAttempt(r.Context(), svc.attempts, user.Email, ipHash, true, "")
	svc.updateLastLoginIP(r.Context(), user.UserID, ipHash)

	writeJSON(w, http.StatusOK, LoginResponse{
		Token:        tokens.Token,
		RefreshToken: tokens.RefreshToken,
		User: LoginUser{
			UserID: user.UserID,
			Email:  user.Email,
			Name:   user.Name,
			Role:   user.Role,
		},
	})
}

type refreshUserStore interface {
	GetUserByID(context.Context, pgtype.UUID) (dbgen.GetUserByIDRow, error)
}

func NewRefreshHandler(secret string, users refreshUserStore) http.HandlerFunc {
	return newRefreshHandler(secret, users, time.Now)
}

func newRefreshHandler(secret string, users refreshUserStore, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request RefreshRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			writeAuthError(w, http.StatusBadRequest, "请求体格式不正确")
			return
		}
		refreshToken := strings.TrimSpace(request.RefreshToken)
		if refreshToken == "" {
			writeAuthError(w, http.StatusBadRequest, "refresh token 不能为空")
			return
		}

		claims, err := ParseRefreshToken(secret, refreshToken)
		if err != nil {
			writeAuthError(w, http.StatusUnauthorized, "无效或过期的 refresh token")
			return
		}
		var id pgtype.UUID
		if err := id.Scan(claims.UserID); err != nil || !id.Valid {
			writeAuthError(w, http.StatusUnauthorized, "无效或过期的 refresh token")
			return
		}
		user, err := users.GetUserByID(r.Context(), id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeAuthError(w, http.StatusUnauthorized, "登录已失效，请重新登录")
			return
		}
		if err != nil {
			writeAuthError(w, http.StatusInternalServerError, "登录状态检查失败")
			return
		}
		if string(user.Role) != claims.Role || (user.Role != "admin" && user.Role != "editor") {
			writeAuthError(w, http.StatusForbidden, "用户权限已变更，请重新登录")
			return
		}

		tokens, err := IssueTokenPairWithClock(secret, user.UserID.String(), string(user.Role), now)
		if err != nil {
			writeAuthError(w, http.StatusInternalServerError, "登录令牌生成失败")
			return
		}
		writeJSON(w, http.StatusOK, RefreshResponse{
			Token:        tokens.Token,
			RefreshToken: tokens.RefreshToken,
		})
	}
}

func (svc *loginService) allowLoginAttempt(w http.ResponseWriter, r *http.Request, email, ipHash string) bool {
	if svc.attempts == nil {
		return true
	}
	locked, err := isLoginLocked(r.Context(), svc.attempts, email, ipHash, svc.now())
	if err != nil {
		writeAuthError(w, http.StatusInternalServerError, "登录安全检查失败")
		return false
	}
	if locked {
		writeAuthError(w, http.StatusTooManyRequests, "登录失败次数过多，请稍后再试")
		return false
	}
	return true
}

func isLoginLocked(ctx context.Context, store LoginAttemptStore, email string, ipHash string, currentTime time.Time) (bool, error) {
	cutoff := pgtype.Timestamptz{Time: lockoutHistoryStart(currentTime), Valid: true}
	emailFailures, err := store.ListRecentFailedLoginAttemptsByEmail(ctx, dbgen.ListRecentFailedLoginAttemptsByEmailParams{
		CreatedAt: cutoff,
		Email:     email,
	})
	if err != nil {
		return false, err
	}
	if decision := EvaluateLoginLockout(currentTime, loginAttemptTimes(emailFailures)); decision.Locked {
		return true, nil
	}

	ipFailures, err := store.ListRecentFailedLoginAttemptsByIP(ctx, dbgen.ListRecentFailedLoginAttemptsByIPParams{
		CreatedAt: cutoff,
		IpHash:    ipHash,
	})
	if err != nil {
		return false, err
	}
	return EvaluateLoginLockout(currentTime, loginAttemptTimes(ipFailures)).Locked, nil
}

func recordLoginAttempt(ctx context.Context, store LoginAttemptStore, email string, ipHash string, success bool, reason string) {
	if store == nil {
		return
	}
	_, _ = store.CreateLoginAttempt(ctx, dbgen.CreateLoginAttemptParams{
		Email:         email,
		IpHash:        ipHash,
		Success:       success,
		FailureReason: nullableText(reason),
	})
}

func loginAttemptTimes(values []pgtype.Timestamptz) []time.Time {
	result := make([]time.Time, 0, len(values))
	for _, value := range values {
		if value.Valid {
			result = append(result, value.Time)
		}
	}
	return result
}

func ipHashFromRequest(r *http.Request) string {
	host := r.RemoteAddr
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		host = realIP
	} else if parsedHost, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = parsedHost
	}
	sum := sha256.Sum256([]byte(host))
	return hex.EncodeToString(sum[:])
}

func nullableText(value string) pgtype.Text {
	return pgtype.Text{String: value, Valid: value != ""}
}

func writeAuthError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

var ErrUserNotFound = errors.New("user not found")

const dummyPasswordHash = "$2a$10$CwTycUXWue0Thq9StjUM0uJ8cEzXM0FUqrkLwZT72b1Q9n8TaQd8u"
