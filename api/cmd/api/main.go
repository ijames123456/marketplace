// Command api runs the Marketplace REST API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	apispec "github.com/ijames123456/marketplace/api"
	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/httpapi"
	"github.com/ijames123456/marketplace/api/internal/mcpapi"
	"github.com/ijames123456/marketplace/api/internal/postgres"
)

// main runs the server and turns a returned error into exit status 1. It
// takes no arguments (flags are parsed in run) and returns nothing.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run holds the real logic so that deferred calls (stop, cancel) execute
// before the process exits. os.Exit in main would skip them.
//
// It reads its settings from the command-line flags. It returns nil after a
// clean shutdown, or the error that stopped the server from starting or
// shutting down gracefully.
func run() error {
	addr := flag.String("addr", ":8080", "listen address")
	store := flag.String("store", "memory", `where data lives: "memory" (lost on exit) or "postgres" (needs DATABASE_URL)`)
	docs := flag.Bool("docs", false, "serve Swagger UI at /docs (development only)")
	mcpAddr := flag.String("mcp-addr", "", `serve read-only MCP tools at /mcp on this loopback address, for example "127.0.0.1:8081" (empty = off)`)
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// ctx is cancelled when the process receives Ctrl+C or SIGTERM
	// (SIGTERM is what Docker and Kubernetes send on "stop"). It is created
	// first so that Ctrl+C also interrupts a slow database connection at startup.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	data, closeStore, err := openStore(ctx, *store, logger)
	if err != nil {
		return err
	}
	// Deferred calls run in reverse order when run returns, i.e. AFTER
	// srv.Shutdown below has let in-flight requests finish. Closing the pool
	// earlier would break requests that are still using it.
	defer closeStore()

	// This is the ONLY place that knows which Repository is in use. Service
	// and the HTTP handlers are identical for memory and PostgreSQL.
	svc := catalog.NewService(data.products)
	authSvc, err := auth.NewService(data.users, auth.DefaultHashParams)
	if err != nil {
		return err
	}

	cartSvc := cart.NewService(data.carts, svc) // reads products through the catalog Service

	var opts []httpapi.Option
	if *docs {
		opts = append(opts, httpapi.WithDocs(apispec.OpenAPI))
	}

	srv := &http.Server{
		Addr:    *addr,
		Handler: httpapi.NewHandler(svc, authSvc, cartSvc, logger, 5*time.Second, opts...),
		// The zero value of http.Server has NO timeouts: one slow or malicious
		// client could hold a connection open forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	servers := []*http.Server{srv}
	if *mcpAddr != "" {
		mcpSrv, err := newMCPServer(*mcpAddr, svc, logger)
		if err != nil {
			return err
		}
		servers = append(servers, mcpSrv)
	}

	serveErr := make(chan error, len(servers))
	for _, s := range servers {
		go func() {
			logger.Info("listening", "addr", s.Addr)
			serveErr <- s.ListenAndServe()
		}()
	}

	select {
	case err := <-serveErr:
		return err // failed to start, for example the port is already in use
	case <-ctx.Done():
	}

	stop() // restore default behaviour: a second Ctrl+C now kills the process immediately
	logger.Info("shutting down")

	// Stop accepting new connections, let in-flight requests finish (max 10s).
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
	}
	logger.Info("stopped")
	return nil
}

// newMCPServer builds the HTTP server for the MCP adapter. addr must be a
// loopback host:port (see requireLoopback); svc is the same catalog Service
// the REST API uses, so both adapters apply the same rules to the same data.
// It returns the server (not started) or an error for a non-loopback addr.
func newMCPServer(addr string, svc *catalog.Service, logger *slog.Logger) (*http.Server, error) {
	if err := requireLoopback(addr); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpapi.NewHandler(svc, logger))
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}, nil
}

// requireLoopback accepts addr (host:port) only when its host is a loopback IP
// address or "localhost". MCP has no login yet, so anyone who can reach the
// port can read the catalog; binding to 127.0.0.1 keeps it to this machine.
// A name other than "localhost" is refused rather than resolved, because a
// DNS answer can change. It returns nil, or an error that explains the rule.
func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("-mcp-addr %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("-mcp-addr %q: MCP has no authentication yet, so it only listens on loopback (127.0.0.1, [::1] or localhost)", addr)
}

// stores holds the repositories of one storage backend.
type stores struct {
	products catalog.Repository
	users    auth.Repository
	carts    cart.Repository
}

// openStore builds the repositories chosen by the -store flag. The returned
// function releases its resources (it is a no-op for the memory store).
//
// kind is the flag value ("memory" or "postgres"); ctx bounds the database
// connection attempt; logger reports which store is in use. It returns the
// repositories, their close function, and an error for an unknown kind or a failed
// connection.
func openStore(ctx context.Context, kind string, logger *slog.Logger) (stores, func(), error) {
	switch kind {
	case "memory":
		return openMemoryStore(logger), func() {}, nil
	case "postgres":
		return openPostgresStore(ctx, logger)
	default:
		return stores{}, nil, fmt.Errorf("unknown -store %q (want memory or postgres)", kind)
	}
}

// openMemoryStore returns memory repositories with three demo products and no
// users.
// logger receives a warning, because the data is lost when the process exits.
func openMemoryStore(logger *slog.Logger) stores {
	logger.Warn("using the in-memory store: data is lost when the process exits")
	products := catalog.NewMemoryRepository(
		catalog.Product{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth, noise cancelling", Price: 189000, Stock: 5},
		catalog.Product{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
		catalog.Product{ID: "p3", Name: "USB-C Charger", Description: "65W fast charging", Price: 99000, Stock: 12},
	)
	return stores{products: products, users: auth.NewMemoryRepository(), carts: cart.NewMemoryRepository()}
}

// openPostgresStore connects to the database named by DATABASE_URL. ctx bounds
// the connection attempt; logger records success (never the DSN). It returns
// the repositories and pool.Close as its close function, or an error when the
// variable is missing or the database is unreachable.
func openPostgresStore(ctx context.Context, logger *slog.Logger) (stores, func(), error) {
	// Explicit on purpose: silently falling back to memory when the variable
	// is missing would hide a misconfiguration in production.
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return stores{}, nil, errors.New("-store=postgres needs the DATABASE_URL environment variable")
	}
	pool, err := postgres.Open(ctx, dsn)
	if err != nil {
		return stores{}, nil, err
	}
	logger.Info("connected to PostgreSQL") // never log the DSN: it contains the password
	data := stores{
		products: postgres.NewProductRepository(pool),
		users:    postgres.NewAuthRepository(pool),
		carts:    postgres.NewCartRepository(pool),
	}
	return data, pool.Close, nil
}
