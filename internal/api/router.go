package api

import (
	"bytes"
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
	"time"

	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"tcc-server/internal/execution"
)

var errQueueFull = errors.New("queue full")

func NewRouter(cfg Config, cache *execution.Cache) http.Handler {
	slots := semaphore.NewWeighted(40) // VAIDAR ESSE MAXCONCURRENTS AQ TODO

	// junta requests iguais que chegam ao mesmo tempo numa execução #maneiro
	var flight singleflight.Group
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

		key := execution.Key(request)
		if cached := cache.Get(r.Context(), key); cached != nil {
			writeTrace(w, cached, "HIT")
			return
		}

		// a execução segue mesmo se esse cliente sair, pq outros podem estar esperando ela
		ctx := context.WithoutCancel(r.Context())

		// o primeiro request com essa key roda a função. quem chegar com a mesma key
		// enquanto ela roda só espera e recebe o mesmo resultado.
		ran := false
		result, err, _ := flight.Do(key, func() (any, error) {
			ran = true

			// espera até 6s por uma das vagas do pool
			queueCtx, cancel := context.WithTimeout(ctx, 6*time.Second)

			defer cancel()
			if err := slots.Acquire(queueCtx, 1); err != nil {
				return nil, errQueueFull
			}
			defer slots.Release(1)

			trace, err := execution.Run(ctx, request)
			if err != nil {
				return nil, err
			}

			var compressed bytes.Buffer
			gzipWriter := gzip.NewWriter(&compressed)
			_, _ = gzipWriter.Write(trace)
			_ = gzipWriter.Close()

			if execution.Cacheable(trace) {
				cache.Set(ctx, key, compressed.Bytes())
			}

			return compressed.Bytes(), nil
		})

		if errors.Is(err, errQueueFull) {
			writeError(w, http.StatusServiceUnavailable, "deu ruim")
			return
		}

		if err != nil {
			log.Printf("execute: %v", err)
			writeError(w, http.StatusGatewayTimeout, "errooo")
			return
		}

		status := "SHARED"
		if ran {
			status = "MISS"
		}
		writeTrace(w, result.([]byte), status)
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

// writeTrace manda o gz direto, então o cliente precisa aceitar gzip
func writeTrace(w http.ResponseWriter, gz []byte, cacheStatus string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("X-Cache", cacheStatus)
	_, _ = w.Write(gz)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
