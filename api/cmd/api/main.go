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
	"sync"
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
	mcpAddr := flag.String("mcp-addr", "", `serve MCP tools (agent token required) at /mcp on this loopback address, for example "127.0.0.1:8081" (empty = off)`)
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
		if err := requireOtherPort(*addr, *mcpAddr); err != nil {
			return err
		}
		mcpSrv, err := newMCPServer(*mcpAddr, mcpapi.Deps{Catalog: svc, Cart: cartSvc, Auth: authSvc}, logger)
		if err != nil {
			return err
		}
		servers = append(servers, mcpSrv)
	}

	// Bind every port BEFORE serving anything: if the second port is busy we
	// fail here, while nothing is in flight, instead of after REST has already
	// accepted requests that the deferred closeStore would then cut off.
	listeners, err := listenAll(servers)
	if err != nil {
		return err
	}

	serveErr := make(chan error, len(servers))
	for i, s := range servers {
		go func() {
			logger.Info("listening", "addr", listeners[i].Addr().String())
			serveErr <- s.Serve(listeners[i])
		}()
	}

	select {
	case err := <-serveErr:
		// One server died: stop the others too instead of leaving them running.
		return errors.Join(err, shutdownAll(servers))
	case <-ctx.Done():
	}

	stop() // restore default behaviour: a second Ctrl+C now kills the process immediately
	logger.Info("shutting down")

	if err := shutdownAll(servers); err != nil {
		return err
	}
	logger.Info("stopped")
	return nil
}

// listenAll opens a TCP listener for the Addr of every server in servers. If
// one fails, it closes the listeners already opened and returns the error, so
// the caller never has half of the servers bound. It returns the listeners in
// the same order as servers.
func listenAll(servers []*http.Server) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(servers))
	for _, s := range servers {
		ln, err := net.Listen("tcp", s.Addr)
		if err != nil {
			for _, open := range listeners {
				_ = open.Close() // best effort: we are already returning an error
			}
			return nil, err
		}
		listeners = append(listeners, ln)
	}
	return listeners, nil
}

// shutdownAll stops accepting new connections on every server in servers and
// lets in-flight requests finish (max 10s, shared). The servers shut down at
// the same time, and one slow server cannot stop the others from being shut
// down. It returns nil, or every failure joined.
func shutdownAll(servers []*http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errs := make([]error, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Go(func() {
			if err := s.Shutdown(ctx); err != nil {
				errs[i] = fmt.Errorf("graceful shutdown of %s: %w", s.Addr, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// newMCPServer builds the HTTP server for the MCP adapter. addr must be a
// loopback host:port (see requireLoopback); d holds the same Services the REST
// API uses, so both adapters apply the same rules to the same data.
// It returns the server (not started) or an error for a non-loopback addr.
func newMCPServer(addr string, d mcpapi.Deps, logger *slog.Logger) (*http.Server, error) {
	if err := requireLoopback(addr); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpapi.NewHandler(d, logger))
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}, nil
}

// requireOtherPort refuses an MCP address that uses the same port as the REST
// address. On Windows two sockets can bind the same port (for example ":8080"
// and "127.0.0.1:8080"), and loopback traffic would then reach MCP instead of
// REST. restAddr and mcpAddr are host:port values; it returns nil, or an error
// when both give the same port or one cannot be parsed.
func requireOtherPort(restAddr, mcpAddr string) error {
	_, restPort, err := net.SplitHostPort(restAddr)
	if err != nil {
		return fmt.Errorf("-addr %q: %w", restAddr, err)
	}
	_, mcpPort, err := net.SplitHostPort(mcpAddr)
	if err != nil {
		return fmt.Errorf("-mcp-addr %q: %w", mcpAddr, err)
	}
	if restPort == mcpPort {
		return fmt.Errorf("-mcp-addr %q uses the same port as -addr %q: pick another port", mcpAddr, restAddr)
	}
	return nil
}

// requireLoopback accepts addr (host:port) only when its host is a loopback IP
// address or "localhost". MCP carries a bearer token over plain HTTP, so
// anyone on the path could copy it; binding to 127.0.0.1 keeps the traffic on
// this machine.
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
	return fmt.Errorf("-mcp-addr %q: MCP sends bearer tokens without TLS, so it only listens on loopback (127.0.0.1, [::1] or localhost)", addr)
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
