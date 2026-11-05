package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/c-mco/itspartyti.me/internal/db"
	"github.com/c-mco/itspartyti.me/internal/models"
)

func newTestHandler(t *testing.T) (*Handler, *db.DB) {
	t.Helper()
	f, err := os.CreateTemp("", "handler-test-*.db")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	t.Cleanup(func() { os.Remove(f.Name()) })

	d, err := db.New(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })

	h := New(d, "http://localhost:8080", false, testAuthHeader, "")
	return h, d
}

func jsonBody(t *testing.T, v any) *bytes.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(b)
}

const testAuthHeader = "Remote-Email"

// doRequest calls a handler. as, if given, is the signed-in user's email, sent the way nginx
// does after Authelia (the AuthHeader).
func doRequest(t *testing.T, h http.HandlerFunc, method, path string, body *bytes.Reader, as ...string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	var err error
	if body != nil {
		req, err = http.NewRequest(method, path, body)
	} else {
		req, err = http.NewRequest(method, path, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1234"
	for _, email := range as {
		req.Header.Set(testAuthHeader, email)
	}
	rr := httptest.NewRecorder()
	h(rr, req)
	return rr
}

func parseJSON(t *testing.T, rr *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.NewDecoder(rr.Body).Decode(v); err != nil {
		t.Fatalf("parse response JSON: %v (body: %s)", err, rr.Body.String())
	}
}

// registerUser creates an account (accounts are added straight to the DB now; the password is unused).
func registerUser(t *testing.T, h *Handler, email, _ string) {
	t.Helper()
	id, err := generateID()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.DB.CreateUser(&models.User{ID: id, Email: email}); err != nil {
		t.Fatalf("create user: %v", err)
	}
}

// loginUser returns what identifies the user on a request: their email, for doRequest's as.
func loginUser(t *testing.T, h *Handler, email, _ string) string {
	t.Helper()
	return email
}

// ===== Register =====

// ===== Login =====

// ===== Auth requirement =====

func TestLogs_RequiresAuth(t *testing.T) {
	h, _ := newTestHandler(t)
	rr := doRequest(t, h.Logs, http.MethodGet, "/api/logs", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestStats_RequiresAuth(t *testing.T) {
	h, _ := newTestHandler(t)
	rr := doRequest(t, h.Stats, http.MethodGet, "/api/stats", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusUnauthorized)
	}
}

// ===== Logs =====

func TestCreateAndGetLogs(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	// Create log
	rr := doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": 3, "note": "wine"}),
		user)
	if rr.Code != http.StatusOK {
		t.Errorf("create log status: got %d want %d (body: %s)", rr.Code, http.StatusOK, rr.Body.String())
	}

	// Get logs
	rr = doRequest(t, h.Logs, http.MethodGet, "/api/logs", nil, user)
	if rr.Code != http.StatusOK {
		t.Errorf("get logs status: got %d want %d", rr.Code, http.StatusOK)
	}

	var logs []map[string]any
	parseJSON(t, rr, &logs)
	if len(logs) != 1 {
		t.Errorf("expected 1 log, got %d", len(logs))
	}
}

func TestCreateLog_InvalidDate(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "not-a-date", "drinks": 1}),
		user)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestCreateLog_NegativeDrinks(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": -1}),
		user)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestDeleteLog_HappyPath(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": 2}), user)

	req, _ := http.NewRequest(http.MethodDelete, "/api/logs/2024-01-15", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set(testAuthHeader, user)
	rr := httptest.NewRecorder()
	h.DeleteLog(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("status: got %d want %d (body: %s)", rr.Code, http.StatusOK, rr.Body.String())
	}
}

func TestDeleteLog_InvalidDate(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	req, _ := http.NewRequest(http.MethodDelete, "/api/logs/notadate", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set(testAuthHeader, user)
	rr := httptest.NewRecorder()
	h.DeleteLog(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusBadRequest)
	}
}

// ===== Stats =====

func TestStats_HappyPath(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.Stats, http.MethodGet, "/api/stats", nil, user)
	if rr.Code != http.StatusOK {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusOK)
	}

	var stats map[string]any
	parseJSON(t, rr, &stats)
	if _, ok := stats["total_all_time"]; !ok {
		t.Error("missing total_all_time in stats")
	}
	if _, ok := stats["weekly_totals"]; !ok {
		t.Error("missing weekly_totals in stats")
	}
}

// ===== Logout =====

// ===== Data isolation =====

func TestDataIsolation(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	registerUser(t, h, "bob@test.com", "password456")
	aliceCookie := loginUser(t, h, "alice@test.com", "password123")
	bobCookie := loginUser(t, h, "bob@test.com", "password456")

	// Alice logs a drink
	doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": 5}), aliceCookie)

	// Bob should see no logs
	rr := doRequest(t, h.Logs, http.MethodGet, "/api/logs", nil, bobCookie)
	var logs []any
	parseJSON(t, rr, &logs)
	if len(logs) != 0 {
		t.Errorf("bob should see 0 logs, got %d", len(logs))
	}
}

// ===== Delete account =====

// ===== Update profile =====

func TestUpdateProfile_HappyPath(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.UpdateProfile, http.MethodPut, "/api/account",
		jsonBody(t, map[string]string{"email": "alice2@test.com", "display_name": "Alice"}),
		user)
	if rr.Code != http.StatusOK {
		t.Errorf("status: got %d want %d (body: %s)", rr.Code, http.StatusOK, rr.Body.String())
	}

	var data map[string]string
	parseJSON(t, rr, &data)
	if data["email"] != "alice@test.com" { // email is fixed by the Authelia login
		t.Errorf("email: got %q want alice@test.com", data["email"])
	}
	if data["display_name"] != "Alice" {
		t.Errorf("display_name: got %q want Alice", data["display_name"])
	}
}

func TestUpdateProfile_NoAuth(t *testing.T) {
	h, _ := newTestHandler(t)
	rr := doRequest(t, h.UpdateProfile, http.MethodPut, "/api/account",
		jsonBody(t, map[string]string{"email": "alice@test.com"}))
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusUnauthorized)
	}
}

// ===== Change password =====

// ===== Me endpoint =====

func TestMe_HappyPath(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.Me, http.MethodGet, "/api/me", nil, user)
	if rr.Code != http.StatusOK {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusOK)
	}
	var data map[string]string
	parseJSON(t, rr, &data)
	if data["email"] != "alice@test.com" {
		t.Errorf("email: got %q want alice@test.com", data["email"])
	}
}

func TestMe_NoAuth(t *testing.T) {
	h, _ := newTestHandler(t)
	rr := doRequest(t, h.Me, http.MethodGet, "/api/me", nil)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestMe_WrongMethod(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")
	rr := doRequest(t, h.Me, http.MethodPost, "/api/me", nil, user)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

// ===== Security headers and CORS middleware =====

func TestSecurityHeaders(t *testing.T) {
	h, _ := newTestHandler(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req, _ := http.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.SecurityHeaders(inner).ServeHTTP(rr, req)

	for _, hdr := range []string{"X-Content-Type-Options", "X-Frame-Options", "Content-Security-Policy"} {
		if rr.Header().Get(hdr) == "" {
			t.Errorf("missing header: %s", hdr)
		}
	}
}

func TestCORS_Options(t *testing.T) {
	h, _ := newTestHandler(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req, _ := http.NewRequest(http.MethodOptions, "/api/logs", nil)
	req.Header.Set("Origin", "http://localhost:8080")
	rr := httptest.NewRecorder()
	h.CORS(inner).ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusNoContent)
	}
}

func TestCORS_AllowsPUT(t *testing.T) {
	h, _ := newTestHandler(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req, _ := http.NewRequest(http.MethodPut, "/api/account", nil)
	rr := httptest.NewRecorder()
	h.CORS(inner).ServeHTTP(rr, req)
	if !strings.Contains(rr.Header().Get("Access-Control-Allow-Methods"), "PUT") {
		t.Error("CORS should allow PUT")
	}
}

func TestCORS_Normal(t *testing.T) {
	h, _ := newTestHandler(t)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	req, _ := http.NewRequest(http.MethodGet, "/api/logs", nil)
	rr := httptest.NewRecorder()
	h.CORS(inner).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusOK)
	}
}

// ===== Additional edge cases =====

func TestLogs_WrongMethod(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")
	rr := doRequest(t, h.Logs, http.MethodPut, "/api/logs", nil, user)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

func TestStats_WrongMethod(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")
	rr := doRequest(t, h.Stats, http.MethodPost, "/api/stats", nil, user)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

func TestDeleteLog_WrongMethod(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	req, _ := http.NewRequest(http.MethodGet, "/api/logs/2024-01-15", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set(testAuthHeader, user)
	rr := httptest.NewRecorder()
	h.DeleteLog(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusMethodNotAllowed)
	}
}

func TestDeleteLog_NoAuth(t *testing.T) {
	h, _ := newTestHandler(t)
	req, _ := http.NewRequest(http.MethodDelete, "/api/logs/2024-01-15", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	rr := httptest.NewRecorder()
	h.DeleteLog(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusUnauthorized)
	}
}

func TestCreateLog_NoteTooLong(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	longNote := make([]byte, 501)
	for i := range longNote {
		longNote[i] = 'x'
	}
	rr := doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": 1, "note": string(longNote)}),
		user)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestCreateLog_TooManyDrinks(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "alice@test.com", "password123")
	user := loginUser(t, h, "alice@test.com", "password123")

	rr := doRequest(t, h.Logs, http.MethodPost, "/api/logs",
		jsonBody(t, map[string]any{"date": "2024-01-15", "drinks": 101}),
		user)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("status: got %d want %d", rr.Code, http.StatusBadRequest)
	}
}

// ===== Rate limiter =====
