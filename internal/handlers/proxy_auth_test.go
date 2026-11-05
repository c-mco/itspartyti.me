package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// proxyRequest sends a request as if nginx (behind Authelia) had set Remote-Email.
func proxyRequest(h http.HandlerFunc, method, path, email, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if email != "" {
		req.Header.Set("Remote-Email", email)
	}
	rr := httptest.NewRecorder()
	h(rr, req)
	return rr
}

func newProxyHandler(t *testing.T) *Handler {
	t.Helper()
	h, _ := newTestHandler(t)
	registerUser(t, h, "erica@example.com", "password123") // existing account, made before proxy mode
	h.ProxyAuthHeader = "Remote-Email"
	h.ProxyLogoutURL = "https://auth.example.com/logout"
	return h
}

func TestProxyAuth_HeaderSignsIn(t *testing.T) {
	h := newProxyHandler(t)
	rr := proxyRequest(h.Me, http.MethodGet, "/api/me", "Erica@Example.com", "")
	if rr.Code != http.StatusOK {
		t.Fatalf("me: got %d %s", rr.Code, rr.Body)
	}
	var d map[string]string
	parseJSON(t, rr, &d)
	if d["email"] != "erica@example.com" || d["auth"] != "proxy" || d["logout_url"] != "https://auth.example.com/logout" {
		t.Fatalf("me: %v", d)
	}
	if rr := proxyRequest(h.Logs, http.MethodGet, "/api/logs", "erica@example.com", ""); rr.Code != http.StatusOK {
		t.Fatalf("logs: got %d", rr.Code)
	}
}

func TestProxyAuth_NoHeaderOrUnknownUser(t *testing.T) {
	h := newProxyHandler(t)
	for _, email := range []string{"", "stranger@example.com"} {
		rr := proxyRequest(h.Me, http.MethodGet, "/api/me", email, "")
		if rr.Code != http.StatusUnauthorized || !strings.Contains(rr.Body.String(), `"auth":"proxy"`) {
			t.Fatalf("%q: got %d %s", email, rr.Code, rr.Body)
		}
	}
}

func TestProxyAuth_CookieIgnored(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "erica@example.com", "password123")
	cookie := loginUser(t, h, "erica@example.com", "password123")
	h.ProxyAuthHeader = "Remote-Email"
	if rr := doRequest(t, h.Me, http.MethodGet, "/api/me", nil, cookie); rr.Code != http.StatusUnauthorized {
		t.Fatalf("old session cookie still works in proxy mode: %d", rr.Code)
	}
}

func TestProxyAuth_LocalAccountEndpointsOff(t *testing.T) {
	h := newProxyHandler(t)
	cases := []struct {
		name   string
		fn     http.HandlerFunc
		method string
		body   string
	}{
		{"register", h.Register, http.MethodPost, `{"email":"new@example.com","password":"password123"}`},
		{"login", h.Login, http.MethodPost, `{"email":"erica@example.com","password":"password123"}`},
		{"password", h.ChangePassword, http.MethodPut, `{"current_password":"password123","new_password":"password456"}`},
		{"delete", h.DeleteAccount, http.MethodDelete, ""},
	}
	for _, c := range cases {
		if rr := proxyRequest(c.fn, c.method, "/", "erica@example.com", c.body); rr.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", c.name, rr.Code)
		}
	}
	if u, _ := h.DB.GetUserByEmail("erica@example.com"); u == nil {
		t.Fatal("account was deleted")
	}
}

func TestProxyAuth_EmailLockedNameEditable(t *testing.T) {
	h := newProxyHandler(t)
	rr := proxyRequest(h.UpdateProfile, http.MethodPut, "/api/account", "erica@example.com", `{"email":"other@example.com","display_name":"E"}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("email change: got %d", rr.Code)
	}
	rr = proxyRequest(h.UpdateProfile, http.MethodPut, "/api/account", "erica@example.com", `{"email":"erica@example.com","display_name":"Erica"}`)
	if rr.Code != http.StatusOK {
		t.Fatalf("name change: got %d %s", rr.Code, rr.Body)
	}
}
