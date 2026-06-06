package gateway

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"

	"github.com/smshub/smpp-gateway/internal/config"
	"github.com/smshub/smpp-gateway/internal/metrics"
	"github.com/smshub/smpp-gateway/internal/publisher"
	"github.com/smshub/smpp-gateway/internal/registry"
)

// Server accepts inbound SMPP connections and hands each off to a session goroutine.
type Server struct {
	cfg    *config.Config
	pub    *publisher.Publisher
	reg    *registry.Registry
	creds  map[string]config.Credential
	active atomic.Int64
	wg     sync.WaitGroup
}

// NewServer constructs a Server from cfg and a ready Publisher.
func NewServer(cfg *config.Config, pub *publisher.Publisher, reg *registry.Registry) *Server {
	creds := make(map[string]config.Credential, len(cfg.Credentials))
	for _, c := range cfg.Credentials {
		creds[c.SystemID] = c
	}
	return &Server{cfg: cfg, pub: pub, reg: reg, creds: creds}
}

// Listen starts the TCP listener and blocks until ctx is cancelled or a fatal error occurs.
// When ctx is cancelled it stops accepting new connections, waits for all active sessions
// to finish, and returns nil.
func (srv *Server) Listen(ctx context.Context) error {
	ln, err := net.Listen("tcp", srv.cfg.SMPPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", srv.cfg.SMPPAddr, err)
	}
	slog.Info("SMPP listening", "addr", srv.cfg.SMPPAddr, "max_sessions", srv.cfg.MaxSessions)

	// Close the listener when the context is cancelled so Accept returns immediately.
	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				slog.Info("SMPP listener stopped, waiting for sessions to drain")
				srv.wg.Wait()
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}

		if int(srv.active.Load()) >= srv.cfg.MaxSessions {
			slog.Warn("max sessions reached, rejecting", "remote", conn.RemoteAddr())
			conn.Close()
			continue
		}

		srv.active.Add(1)
		metrics.ActiveSessions.Inc()
		srv.wg.Add(1)
		go func(c net.Conn) {
			defer srv.active.Add(-1)
			defer metrics.ActiveSessions.Dec()
			defer srv.wg.Done()
			s := newSession(c, srv.pub, srv.reg, srv.cfg.IdleTimeout)
			s.handle(srv.creds)
		}(conn)
	}
}
