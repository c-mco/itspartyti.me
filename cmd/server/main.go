package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/c-mco/itspartyti.me/internal/db"
	"github.com/c-mco/itspartyti.me/internal/handlers"
)

//go:embed frontend
var frontendFS embed.FS

var (
	version   = "dev"
	startTime = time.Now()
)

func main() {
	port := getenv("PORT", "8080")
	// Loopback only: nginx (behind Authelia) is the only way in, and it asserts who you are.
	bindAddr := getenv("BIND_ADDR", "127.0.0.1")
	dbPath := getenv("DB_PATH", "./data/itspartyti.me.db")
	origin := getenv("ORIGIN", "http://localhost:"+port)
	env := getenv("ENV", "development")
	isProd := env == "production"

	// Ensure data directory exists
	if err := os.MkdirAll("./data", 0750); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	database, err := db.New(dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer database.Close()

	if ip := net.ParseIP(bindAddr); ip == nil || !ip.IsLoopback() {
		log.Fatalf("BIND_ADDR must be a loopback address (got %q): the app trusts the sign-in header", bindAddr)
	}
	authHeader := getenv("AUTH_PROXY_HEADER", "Remote-Email")
	h := handlers.New(database, origin, isProd, authHeader, getenv("AUTH_LOGOUT_URL", ""))

	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "ok",
			"version": version,
			"uptime":  time.Since(startTime).Round(time.Second).String(),
		})
	})

	// API routes
	mux.HandleFunc("/api/logs", h.Logs)
	mux.HandleFunc("/api/logs/", h.DeleteLog)
	mux.HandleFunc("/api/stats", h.Stats)
	mux.HandleFunc("/api/me", h.Me)
	mux.HandleFunc("/api/account", h.UpdateProfile)
	mux.HandleFunc("/api/drinks/add", h.AddDrink)

	// Frontend static files
	sub, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		log.Fatalf("embed frontend: %v", err)
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/", cacheHeaders(fileServer))

	handler := h.CORS(h.SecurityHeaders(mux))

	// Local development without nginx/Authelia: act as this user. Never in production.
	if dev := getenv("DEV_USER_EMAIL", ""); dev != "" {
		if isProd {
			log.Fatalf("DEV_USER_EMAIL is not allowed with ENV=production")
		}
		inner := handler
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set(authHeader, dev)
			inner.ServeHTTP(w, r)
		})
		log.Printf("dev: signed in as %s", dev)
	}

	addr := bindAddr + ":" + port
	log.Printf("starting server on %s (env=%s, version=%s)", addr, env, version)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("listen: %v", err)
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func cacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// HTML: no cache
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		} else {
			// CSS/JS: cache for 1 hour
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}
