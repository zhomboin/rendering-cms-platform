package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"rendering-cms-platform/backend/internal/database/dbgen"
)

func TestLoginHandlerRejectsLockedLoginBeforePasswordLookup(t *testing.T) {
	now := time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)
	store := &loginAttemptStoreStub{
		emailFailures: []pgtype.Timestamptz{
			{Time: now.Add(-4 * time.Minute), Valid: true},
			{Time: now.Add(-3 * time.Minute), Valid: true},
			{Time: now.Add(-2 * time.Minute), Valid: true},
			{Time: now.Add(-1 * time.Minute), Valid: true},
			{Time: now.Add(-10 * time.Second), Valid: true},
		},
	}
	finder := &userFinderStub{}
	handler := NewLoginHandler(testLoginDeps(finder, store, now))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
		"email": "admin@example.com",
		"password": "wrong-password"
	}`))
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if finder.called {
		t.Fatal("user finder should not be called while login is locked")
	}
}

func TestLoginHandlerReturnsRefreshToken(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	passwordHash, err := HashPassword("correct-password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	finder := &userFinderStub{user: UserRecord{
		UserID:       "user-1",
		Email:        "admin@example.com",
		Name:         "Admin",
		PasswordHash: passwordHash,
		Role:         "admin",
	}}
	handler := NewLoginHandler(testLoginDeps(finder, nil, now))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
		"email": "admin@example.com",
		"password": "correct-password"
	}`))
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response LoginResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if response.Token == "" || response.RefreshToken == "" {
		t.Fatalf("token response = %#v, want access and refresh token", response)
	}
	if _, err := ParseAccessToken("secret-32-characters-minimum-value", response.Token); err != nil {
		t.Fatalf("access token invalid: %v", err)
	}
	if _, err := ParseRefreshToken("secret-32-characters-minimum-value", response.RefreshToken); err != nil {
		t.Fatalf("refresh token invalid: %v", err)
	}
}

func TestRefreshHandlerIssuesNewTokenPair(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	pair, err := IssueTokenPairWithClock(testMFASecret, testMFAUserID, "admin", func() time.Time {
		return now
	})
	if err != nil {
		t.Fatalf("IssueTokenPairWithClock() returned error: %v", err)
	}
	handler := newRefreshHandler(testMFASecret, refreshUserStub{role: "admin"}, func() time.Time {
		return now.Add(time.Hour)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{
		"refreshToken": "`+pair.RefreshToken+`"
	}`))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response RefreshResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if response.Token == "" || response.RefreshToken == "" {
		t.Fatalf("refresh response = %#v, want access and refresh token", response)
	}
	claims, err := ParseAccessToken("secret-32-characters-minimum-value", response.Token)
	if err != nil {
		t.Fatalf("access token invalid: %v", err)
	}
	if claims.UserID != testMFAUserID || claims.Role != "admin" {
		t.Fatalf("claims = %#v, want refreshed original user", claims)
	}
}

func TestRefreshHandlerRejectsAccessToken(t *testing.T) {
	pair, err := IssueTokenPair("secret-32-characters-minimum-value", "user-1", "admin")
	if err != nil {
		t.Fatalf("IssueTokenPair() returned error: %v", err)
	}
	handler := NewRefreshHandler(testMFASecret, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{
		"refreshToken": "`+pair.Token+`"
	}`))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

type refreshUserStub struct {
	role dbgen.UserRole
	err  error
}

func (s refreshUserStub) GetUserByID(_ context.Context, id pgtype.UUID) (dbgen.GetUserByIDRow, error) {
	return dbgen.GetUserByIDRow{UserID: id, Role: s.role}, s.err
}

func TestRefreshRejectsChangedOrUnavailableAccount(t *testing.T) {
	for _, tc := range []struct {
		name   string
		users  refreshUserStub
		status int
	}{
		{"删除账号", refreshUserStub{err: pgx.ErrNoRows}, http.StatusUnauthorized},
		{"权限变更", refreshUserStub{role: "editor"}, http.StatusForbidden},
		{"查询失败", refreshUserStub{err: errBoom}, http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pair, err := IssueTokenPair(testMFASecret, testMFAUserID, "admin")
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+pair.RefreshToken+`"}`))
			rec := httptest.NewRecorder()
			NewRefreshHandler(testMFASecret, tc.users).ServeHTTP(rec, req)
			if rec.Code != tc.status || strings.Contains(rec.Body.String(), `"refreshToken":`) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestLoginHandlerRecordsFailedAttempt(t *testing.T) {
	store := &loginAttemptStoreStub{}
	finder := &userFinderStub{returnErr: ErrUserNotFound}
	handler := NewLoginHandler(testLoginDeps(finder, store, time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
		"email": "missing@example.com",
		"password": "wrong-password"
	}`))
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status code = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if store.createdAttempt.Email == "" || store.createdAttempt.Success {
		t.Fatalf("created attempt = %#v, want failed valid attempt", store.createdAttempt)
	}
	if store.createdAttempt.Email != "missing@example.com" {
		t.Fatalf("email = %q, want missing@example.com", store.createdAttempt.Email)
	}
}

func TestLoginHandlerIgnoresSpoofedForwardedFor(t *testing.T) {
	store := &loginAttemptStoreStub{}
	finder := &userFinderStub{returnErr: ErrUserNotFound}
	handler := NewLoginHandler(testLoginDeps(finder, store, time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
		"email": "missing@example.com",
		"password": "wrong-password"
	}`))
	req.RemoteAddr = "192.0.2.10:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	want := sha256String("192.0.2.10")
	if store.createdAttempt.IpHash != want {
		t.Fatalf("ip hash = %q, want remote address hash %q", store.createdAttempt.IpHash, want)
	}
}

func TestLoginHandlerDoesNotCombineEmailAndIPFailures(t *testing.T) {
	now := time.Date(2026, 5, 12, 12, 0, 0, 0, time.UTC)
	store := &loginAttemptStoreStub{
		emailFailures: []pgtype.Timestamptz{
			{Time: now.Add(-4 * time.Minute), Valid: true},
			{Time: now.Add(-3 * time.Minute), Valid: true},
			{Time: now.Add(-2 * time.Minute), Valid: true},
		},
		ipFailures: []pgtype.Timestamptz{
			{Time: now.Add(-1 * time.Minute), Valid: true},
			{Time: now.Add(-10 * time.Second), Valid: true},
		},
	}
	finder := &userFinderStub{returnErr: ErrUserNotFound}
	handler := NewLoginHandler(testLoginDeps(finder, store, now))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{
		"email": "missing@example.com",
		"password": "wrong-password"
	}`))
	req.RemoteAddr = "192.0.2.10:12345"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("login should not be locked when email and IP failures are separately below threshold")
	}
	if !finder.called {
		t.Fatal("user finder should be called when neither independent lockout threshold is reached")
	}
}

func sha256String(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func testLoginDeps(finder UserFinder, store LoginAttemptStore, now time.Time) LoginDeps {
	return LoginDeps{
		Secret:   "secret-32-characters-minimum-value",
		Finder:   finder,
		Attempts: store,
		Now:      func() time.Time { return now },
	}
}

type userFinderStub struct {
	called    bool
	returnErr error
	user      UserRecord
}

func (s *userFinderStub) FindUserByEmail(ctx context.Context, email string) (UserRecord, error) {
	s.called = true
	if s.returnErr != nil {
		return UserRecord{}, s.returnErr
	}
	return s.user, nil
}

type loginAttemptStoreStub struct {
	emailFailures  []pgtype.Timestamptz
	ipFailures     []pgtype.Timestamptz
	outcomes       []bool
	createdAttempt dbgen.CreateLoginAttemptParams
}

func (s *loginAttemptStoreStub) ListRecentFailedLoginAttemptsByEmail(ctx context.Context, arg dbgen.ListRecentFailedLoginAttemptsByEmailParams) ([]pgtype.Timestamptz, error) {
	return s.emailFailures, nil
}

func (s *loginAttemptStoreStub) ListRecentFailedLoginAttemptsByIP(ctx context.Context, arg dbgen.ListRecentFailedLoginAttemptsByIPParams) ([]pgtype.Timestamptz, error) {
	return s.ipFailures, nil
}

func (s *loginAttemptStoreStub) CreateLoginAttempt(ctx context.Context, arg dbgen.CreateLoginAttemptParams) (dbgen.LoginAttempt, error) {
	s.createdAttempt = arg
	return dbgen.LoginAttempt{}, nil
}

func (s *loginAttemptStoreStub) ListRecentLoginAttemptOutcomes(ctx context.Context, arg dbgen.ListRecentLoginAttemptOutcomesParams) ([]bool, error) {
	return s.outcomes, nil
}
