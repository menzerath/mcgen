// Package web provides a web API for the generator.
package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/menzerath/mcgen/assets"
	"github.com/menzerath/mcgen/generator"
	"github.com/menzerath/mcgen/metrics"
)

// limits to keep a single request from blocking the generator or flooding the log
const (
	maxRequestBytes = 16 << 10
	maxTextLength   = 200
)

// WebAPI provides a web API for the generator.
type WebAPI struct {
	Generator *generator.Generator
}

// New returns a new WebAPI.
func New(generator *generator.Generator) WebAPI {
	return WebAPI{
		Generator: generator,
	}
}

// StartWebAPI starts the WebAPI, registers all routes and blocks until the server is shut down.
func (web WebAPI) StartWebAPI() {
	mux := http.NewServeMux()

	// register API routes
	mux.HandleFunc("GET /a.php", web.legacyAPIQuery)
	web.registerLegacyPathRoutes(mux)
	mux.HandleFunc("GET /api/v1/achievement", web.achievementGet)
	mux.HandleFunc("POST /api/v1/achievement", web.achievementPost)

	// register the icon list used by the UI
	icons, err := web.icons()
	if err != nil {
		slog.Error("building icon list", "error", err)
		os.Exit(1)
	}
	mux.HandleFunc("GET /api/v1/icons", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		writeJSON(w, http.StatusOK, icons)
	})

	// serve embedded static files for requests that don't match any API route
	subFS, err := fs.Sub(static, "static")
	if err != nil {
		slog.Error("creating static sub-filesystem", "error", err)
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(subFS))

	// serve static files; fall back to a custom 404 for anything else
	// GET only, so that a wrong method on an API route still gets a 405
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "."
		}
		if _, err := subFS.Open(path); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.Error(w, `Whatever you are looking for, it's not here ¯\_(ツ)_/¯`, http.StatusNotFound)
	})

	// determine the port to listen on
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:    fmt.Sprintf(":%s", port),
		Handler: serverHeader(prometheusMiddleware(slogLoggingMiddleware(mux))),

		// also limits the URL, which the legacy routes carry the text in
		MaxHeaderBytes: maxRequestBytes,

		// without these, slow or idle clients keep their connection forever
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       time.Minute,
	}

	// Ctrl+C sends SIGINT, `docker stop` sends SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// listen on configured port
	slog.Info("web api starting", "port", port)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("web api listening", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	stop() // a second signal kills the process right away

	// Shutdown blocks until running requests are done, so it has to run here and not in a goroutine
	slog.Info("stopping web api")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("stopping web api failed", "error", err)
	}
	slog.Warn("web api stopped")
}

// serverHeader sets the Server header on every response.
func serverHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "mcgen")
		next.ServeHTTP(w, r)
	})
}

// icons returns all icons including their images, so the UI needs only one request for them.
func (web WebAPI) icons() ([]Icon, error) {
	var icons []Icon
	for _, name := range web.Generator.IconNames() {
		content, err := assets.Icons.ReadFile("icons/" + name + ".png")
		if err != nil {
			return nil, fmt.Errorf("reading icon %s: %w", name, err)
		}
		icons = append(icons, Icon{Name: name, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(content)})
	}
	return icons, nil
}

// writeJSON writes v as JSON with the given HTTP status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (web WebAPI) legacyAPIQuery(w http.ResponseWriter, r *http.Request) {
	// map the legacy icon ID to the new background name
	background, _ := assets.LegacyIconMappings[r.URL.Query().Get("i")]

	// decide on the output type
	output := AchievementOutputTypeDefault
	if r.URL.Query().Get("d") == "1" {
		output = AchievementOutputTypeDownload
	}

	web.generateAndReturnAchievement(w, AchievementRequest{
		Background: background,
		Title:      r.URL.Query().Get("h"),
		Text:       r.URL.Query().Get("t"),
		Output:     output,
	})
}

// registerLegacyPathRoutes accepts the legacy URL with and without a trailing slash, ignoring anything after it.
func (web WebAPI) registerLegacyPathRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /a/{background}/{title}/{text}", web.legacyAPIPath)
	mux.HandleFunc("GET /a/{background}/{title}/{text}/{rest...}", web.legacyAPIPath)
}

func (web WebAPI) legacyAPIPath(w http.ResponseWriter, r *http.Request) {
	// map the legacy icon ID to the new background name
	background, _ := assets.LegacyIconMappings[r.PathValue("background")]

	// legacy URLs use "+" for spaces, which PathValue keeps, so decode the raw segments ourselves
	// EscapedPath is always validly escaped, so decoding cannot fail
	segments := strings.Split(r.URL.EscapedPath(), "/") // "", "a", background, title, text, ...
	title, _ := url.QueryUnescape(segments[3])
	text, _ := url.QueryUnescape(segments[4])

	web.generateAndReturnAchievement(w, AchievementRequest{
		Background: background,
		Title:      title,
		Text:       text,
		Output:     AchievementOutputTypeDefault,
	})
}

func (web WebAPI) achievementGet(w http.ResponseWriter, r *http.Request) {
	web.generateAndReturnAchievement(w, AchievementRequest{
		Background: r.URL.Query().Get("background"),
		Title:      r.URL.Query().Get("title"),
		Text:       r.URL.Query().Get("text"),
		Output:     AchievementOutputType(r.URL.Query().Get("output")),
	})
}

func (web WebAPI) achievementPost(w http.ResponseWriter, r *http.Request) {
	var request AchievementRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{
			Error:   err.Error(),
			Message: "invalid request body",
		})
		return
	}

	web.generateAndReturnAchievement(w, request)
}

func (web WebAPI) generateAndReturnAchievement(w http.ResponseWriter, request AchievementRequest) {
	if utf8.RuneCountInString(request.Title) > maxTextLength || utf8.RuneCountInString(request.Text) > maxTextLength {
		message := fmt.Sprintf("title and text must be at most %d characters", maxTextLength)
		writeJSON(w, http.StatusBadRequest, ErrorResponse{
			Error:   message,
			Message: message,
		})
		return
	}

	timeStart := time.Now()
	achievement, err := web.Generator.Generate(request.Background, request.Title, request.Text)
	if err != nil {
		if err == generator.ErrUnknownBackground {
			writeJSON(w, http.StatusBadRequest, ErrorResponse{
				Error:   err.Error(),
				Message: "unknown background",
			})
			return
		}

		slog.Error("generating image", "error", err)
		writeJSON(w, http.StatusInternalServerError, ErrorResponse{
			Error:   err.Error(),
			Message: "could not generate achievement",
		})
		return
	}
	metrics.AchievementGenerationRuntime.Observe(time.Since(timeStart).Seconds())
	slog.Info(
		"generated image",
		"background", request.Background,
		"title", request.Title,
		"text", request.Text,
		"runtime", time.Since(timeStart).Seconds(),
	)

	// the same request always draws the same picture, so let browsers and proxies keep it for a day
	w.Header().Set("Cache-Control", "public, max-age=86400")

	if request.Output == AchievementOutputTypeDownload {
		w.Header().Set("Content-Disposition", "attachment; filename=achievement.png")
	}
	w.Header().Set("Content-Type", "image/png")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(achievement)
}
