package api

import (
	"context"
	"log"
	"net/http"
	"sync"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5/middleware"

	"tcc-server/internal/sandbox"
	"tcc-server/internal/session"
)

// Requisição /ws
// Servidor está encerrando? sim → ERRO
// Tem vaga para outra sessão? não → ERRO (VERIFICAR ISSO AINDA)
// Valida origem e aceita WebSocket
// Define limites de tamanho e duração
// Cria e executa session.Session
// Sessão termina e libera a vaga

type WebsocketHandler struct {
	sandboxManager *sandbox.Manager
	config         Config

	ctx    context.Context
	cancel context.CancelFunc
	slots  chan struct{}

	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

func NewWebsocketHandler(rootCtx context.Context, sandboxManager *sandbox.Manager, cfg Config) *WebsocketHandler {
	ctx, cancel := context.WithCancel(rootCtx)

	return &WebsocketHandler{
		sandboxManager: sandboxManager,
		config:         cfg,
		ctx:            ctx,
		cancel:         cancel,
		// Exemplo com limite 2:
		//  Sessão A → ocupa slot 1
		//  Sessão B → ocupa slot 2
		//  Sessão C → recebe 503
		//  Sessão A termina → libera slot
		//  Sessão C pode tentar novamente
		slots: make(chan struct{}, cfg.MaxSessions), // semaphore to limit concurrent sessions
	}
}

func (h *WebsocketHandler) Serve(w http.ResponseWriter, r *http.Request) {
	if !h.tryRegisterSession() { // when shutting down, rejects new sessions.
		http.Error(w, "server is shutting down", http.StatusServiceUnavailable)
		return
	}
	defer h.wg.Done()

	// @todo: TALVEZ TENHA ALGUM JEITO MAIS ORGANIZADO DE FAZER ISSO, MAS NÃO IMPORTA POR ENQUANTO
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }() // frees the slot when the session ends
	default:
		http.Error(w, "server is at session capacity", http.StatusServiceUnavailable)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.config.AllowedOrigins})
	if err != nil {
		log.Printf("accept websocket: %v", err)
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(h.config.MaxMessageBytes)

	ctx, cancel := context.WithTimeout(h.ctx, h.config.MaxSessionDuration)
	defer cancel()

	log.Printf("client connected: %s", r.RemoteAddr)
	session.New(conn, middleware.GetReqID(r.Context()), h.config.IdleTimeout).Run(ctx, h.sandboxManager)
	log.Printf("client disconnected: %s", r.RemoteAddr)
}

func (h *WebsocketHandler) tryRegisterSession() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed || h.ctx.Err() != nil {
		return false
	}

	h.wg.Add(1) // adds +1 connection to the wg
	return true
}

// shjuts down all ws connections
func (h *WebsocketHandler) Shutdown(ctx context.Context) error {

	h.mu.Lock()
	if !h.closed {
		h.closed = true // blocks new sessions
		h.cancel()      // cancels all existing sessions
	}
	h.mu.Unlock()

	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
