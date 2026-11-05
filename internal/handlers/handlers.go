package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/c-mco/itspartyti.me/internal/db"
	"github.com/c-mco/itspartyti.me/internal/models"
)

const (
	maxDisplayNameLen = 64
	maxNoteLen        = 500
)

// Handler holds all dependencies.
//
// There are no logins in the app itself: nginx sends every request through Authelia and
// puts the signed-in person's email in AuthHeader, which is matched to an account by email.
// That's only safe because the server listens on 127.0.0.1 (enforced in main).
type Handler struct {
	DB         *db.DB
	Origin     string
	IsProd     bool
	AuthHeader string // e.g. "Remote-Email"
	LogoutURL  string // where the logout button goes (Authelia's logout)
}

func New(database *db.DB, origin string, isProd bool, authHeader, logoutURL string) *Handler {
	return &Handler{
		DB:         database,
		Origin:     origin,
		IsProd:     isProd,
		AuthHeader: authHeader,
		LogoutURL:  logoutURL,
	}
}

// --- Helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// requireAuth returns the signed-in user's account (as a Session carrying the user ID),
// or nil if the proxy sent no email or it doesn't match an account.
func (h *Handler) requireAuth(r *http.Request) (*models.Session, error) {
	email := strings.ToLower(strings.TrimSpace(r.Header.Get(h.AuthHeader)))
	if email == "" {
		return nil, nil
	}
	u, err := h.DB.GetUserByEmail(email)
	if err != nil || u == nil {
		return nil, err
	}
	return &models.Session{UserID: u.ID}, nil
}

// resolveUserID resolves the authenticated user ID from the request.
func (h *Handler) resolveUserID(r *http.Request) (string, error) {
	session, err := h.requireAuth(r)
	if err != nil {
		return "", err
	}
	if session != nil {
		return session.UserID, nil
	}
	return "", nil
}

// --- Security headers middleware ---

func (h *Handler) SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		csp := "default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'"
		w.Header().Set("Content-Security-Policy", csp)
		if h.IsProd {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// --- CORS middleware ---

func (h *Handler) CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := h.Origin
		if !h.IsProd {
			origin = r.Header.Get("Origin")
			if origin == "" {
				origin = "*"
			}
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Register ---

// --- Login ---

// --- Logout ---

// --- Logs ---

func (h *Handler) Logs(w http.ResponseWriter, r *http.Request) {
	session, err := h.requireAuth(r)
	if err != nil || session == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.getLogs(w, r, session.UserID)
	case http.MethodPost:
		h.createLog(w, r, session.UserID)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handler) getLogs(w http.ResponseWriter, r *http.Request, userID string) {
	logs, err := h.DB.GetLogs(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if logs == nil {
		logs = []*models.Log{}
	}
	writeJSON(w, http.StatusOK, logs)
}

func (h *Handler) createLog(w http.ResponseWriter, r *http.Request, userID string) {
	var req struct {
		Date   string `json:"date"`
		Drinks int    `json:"drinks"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate date format
	if _, err := time.Parse("2006-01-02", req.Date); err != nil {
		writeError(w, http.StatusBadRequest, "invalid date format, expected YYYY-MM-DD")
		return
	}
	if req.Drinks < 0 || req.Drinks > 100 {
		writeError(w, http.StatusBadRequest, "drinks must be between 0 and 100")
		return
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > maxNoteLen {
		writeError(w, http.StatusBadRequest, "note too long")
		return
	}

	id, err := generateID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	l := &models.Log{
		ID:     id,
		UserID: userID,
		Date:   req.Date,
		Drinks: req.Drinks,
		Note:   note,
	}
	if err := h.DB.UpsertLog(l); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// --- Delete log ---

func (h *Handler) DeleteLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	session, err := h.requireAuth(r)
	if err != nil || session == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Extract date from URL: /api/logs/2024-01-15
	path := strings.TrimPrefix(r.URL.Path, "/api/logs/")
	date := strings.TrimSpace(path)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		writeError(w, http.StatusBadRequest, "invalid date format")
		return
	}

	if err := h.DB.DeleteLog(session.UserID, date); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "deleted"})
}

// --- Stats ---

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	session, err := h.requireAuth(r)
	if err != nil || session == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	stats, err := h.DB.GetStats(session.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// --- Account (profile update + delete) ---

func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	session, err := h.requireAuth(r)
	if err != nil || session == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Only the name can change: the email is what links the account to the Authelia login.
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if len(displayName) > maxDisplayNameLen {
		writeError(w, http.StatusBadRequest, "name too long (max 64 characters)")
		return
	}

	u, err := h.DB.GetUserByID(session.UserID)
	if err != nil || u == nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := h.DB.UpdateUserProfile(session.UserID, u.Email, displayName); err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"email":        u.Email,
		"display_name": displayName,
	})
}

// --- Change password ---

// --- Add drink (quick +1) ---

func (h *Handler) AddDrink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	userID, err := h.resolveUserID(r)
	if err != nil || userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	today := time.Now().Format("2006-01-02")

	id, err := generateID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	drinks, err := h.DB.IncrementDrinks(userID, today, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"date": today, "drinks": drinks})
}

// --- Me ---

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	session, err := h.requireAuth(r)
	if err != nil || session == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "no account for this login"})
		return
	}

	user, err := h.DB.GetUserByID(session.UserID)
	if err != nil || user == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "no account for this login"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"logout_url":   h.LogoutURL,
		"email":        user.Email,
		"display_name": user.DisplayName,
		// Legacy field for any clients still checking 'username'
		"username": user.Email,
	})
}
