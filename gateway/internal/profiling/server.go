package profiling

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	netpprof "net/http/pprof"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NewServer returns an HTTP server that exposes standard Go pprof endpoints under /debug/pprof/.
func NewServer(addr string) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", netpprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", netpprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", netpprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", netpprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", netpprof.Trace)
	mux.Handle("/debug/pprof/goroutine", netpprof.Handler("goroutine"))
	mux.Handle("/debug/pprof/heap", netpprof.Handler("heap"))
	mux.Handle("/debug/pprof/allocs", netpprof.Handler("allocs"))
	mux.Handle("/debug/pprof/block", netpprof.Handler("block"))
	mux.Handle("/debug/pprof/mutex", netpprof.Handler("mutex"))
	mux.Handle("/debug/pprof/threadcreate", netpprof.Handler("threadcreate"))

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
}

// Run serves pprof until ctx is canceled, then shuts down gracefully.
func Run(ctx context.Context, addr string) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return nil
	}

	srv := NewServer(addr)
	errCh := make(chan error, 1)
	go func() {
		log.Printf("pprof listening on %s (/debug/pprof/)", addr)
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

// CaptureOptions controls profile collection during a load test.
type CaptureOptions struct {
	BaseURL    string
	OutputDir  string
	CPUSeconds int
}

// CaptureDuring runs fn while collecting CPU profile and writes snapshot profiles to OutputDir.
func CaptureDuring(ctx context.Context, opts CaptureOptions, fn func(context.Context) error) error {
	base := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if base == "" {
		return fmt.Errorf("pprof base URL is required")
	}
	if opts.CPUSeconds <= 0 {
		opts.CPUSeconds = 30
	}
	if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
		return fmt.Errorf("mkdir output dir: %w", err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cpuDone := make(chan error, 1)
	go func() {
		cpuDone <- downloadProfile(
			runCtx,
			fmt.Sprintf("%s/debug/pprof/profile?seconds=%d", base, opts.CPUSeconds),
			filepath.Join(opts.OutputDir, "cpu.prof"),
		)
	}()

	loadErr := fn(runCtx)
	if err := <-cpuDone; err != nil {
		return fmt.Errorf("cpu profile: %w", err)
	}

	snapshots := map[string]string{
		"heap.prof":      "heap",
		"allocs.prof":    "allocs",
		"goroutine.prof": "goroutine",
	}
	for fileName, profileName := range snapshots {
		if err := downloadProfile(
			ctx,
			fmt.Sprintf("%s/debug/pprof/%s", base, profileName),
			filepath.Join(opts.OutputDir, fileName),
		); err != nil {
			return fmt.Errorf("%s profile: %w", profileName, err)
		}
	}

	return loadErr
}

func downloadProfile(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("GET %s: status=%d body=%s", url, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := io.Copy(file, resp.Body); err != nil {
		return err
	}
	log.Printf("pprof saved %s", path)
	return nil
}
