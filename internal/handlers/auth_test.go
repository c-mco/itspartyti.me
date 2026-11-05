package handlers

import (
	"net/http"
	"testing"
)

// Sign-in is whatever email nginx (after Authelia) puts in the auth header.

func TestAuth_HeaderSignsIn(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "erica@example.com", "")
	h.LogoutURL = "https://auth.example.com/logout"

	rr := doRequest(t, h.Me, http.MethodGet, "/api/me", nil, "Erica@Example.com") // case-insensitive
	if rr.Code != http.StatusOK {
		t.Fatalf("me: got %d %s", rr.Code, rr.Body)
	}
	var d map[string]string
	parseJSON(t, rr, &d)
	if d["email"] != "erica@example.com" || d["logout_url"] != "https://auth.example.com/logout" {
		t.Fatalf("me: %v", d)
	}
}

func TestAuth_NoHeaderOrUnknownUser(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "erica@example.com", "")
	for _, as := range [][]string{nil, {""}, {"stranger@example.com"}} {
		if rr := doRequest(t, h.Me, http.MethodGet, "/api/me", nil, as...); rr.Code != http.StatusUnauthorized {
			t.Errorf("%v: got %d, want 401", as, rr.Code)
		}
		if rr := doRequest(t, h.Logs, http.MethodGet, "/api/logs", nil, as...); rr.Code != http.StatusUnauthorized {
			t.Errorf("%v logs: got %d, want 401", as, rr.Code)
		}
	}
}

func TestAuth_ProfileChangesNameNotEmail(t *testing.T) {
	h, _ := newTestHandler(t)
	registerUser(t, h, "erica@example.com", "")
	rr := doRequest(t, h.UpdateProfile, http.MethodPut, "/api/account",
		jsonBody(t, map[string]string{"email": "other@example.com", "display_name": "Erica"}), "erica@example.com")
	if rr.Code != http.StatusOK {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
	u, _ := h.DB.GetUserByEmail("erica@example.com")
	if u == nil || u.DisplayName != "Erica" {
		t.Fatalf("user after update: %+v", u)
	}
	if other, _ := h.DB.GetUserByEmail("other@example.com"); other != nil {
		t.Fatal("email was changed")
	}
}
