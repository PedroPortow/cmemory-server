package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"tcc-server/internal/execution"
)

func NewRouter(cfg Config) http.Handler {
	slots := make(chan struct{}, max(1, cfg.MaxConcurrent))
	router := http.NewServeMux()

	router.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})

	router.HandleFunc("POST /api/execute", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10) // JSON escaping can expand each source/input byte up to six bytes.

		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()

		var request execution.Request
		if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF {
			writeError(w, http.StatusBadRequest, "json invalido.")
			return
		}

		if strings.TrimSpace(request.Source) == "" {
			writeError(w, http.StatusBadRequest, "erro: ")
			return
		}

		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			writeError(w, http.StatusServiceUnavailable, "deu ruim")
			return
		}

		trace, err := execution.Run(r.Context(), request)

		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}

			log.Printf("execute: %v", err)
			writeError(w, http.StatusGatewayTimeout, "errooo")
			return
		}

		w.Header().Set("Content-Type", "application/json")

		// TODO: gzip on caddy? idk
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			_, _ = w.Write(trace)
			return
		}

		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		_, _ = gz.Write(trace)
		_ = gz.Close()
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Add("Vary", "Origin")

		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)

			if err != nil || (!slices.Contains(cfg.AllowedOrigins, origin) && parsed.Host != r.Host) {
				writeError(w, http.StatusForbidden, "bloqueado pelo CORS AMIGO BOA TENATIVA")
				return
			}

			w.Header().Set("Access-Control-Allow-Origin", origin)
		}

		if r.Method == http.MethodOptions && r.URL.Path == "/api/execute" {
			w.Header().Set("Access-Control-Allow-Methods", "POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		router.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
