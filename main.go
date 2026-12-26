// AI Disk Doctor serves an embedded dashboard on a private loopback listener.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"time"

	"aidiskdoctor/internal/platform"
	"aidiskdoctor/internal/scan"
)

//go:embed web/*
var web embed.FS

const version = "0.2.3"

type status struct {
	State    string        `json:"state"`
	Progress scan.Progress `json:"progress"`
	Error    string        `json:"error,omitempty"`
}

type result struct {
	Roots    []string    `json:"roots"`
	Finished time.Time   `json:"finished"`
	Report   scan.Report `json:"report"`
}

type app struct {
	mu          sync.Mutex
	host, token string
	files       http.Handler
	state       status
	current     *result
	cancel      context.CancelFunc
	picking     bool
	last        time.Time
	ctx         context.Context
	stop        context.CancelFunc
}

func newApp(ctx context.Context, stop context.CancelFunc, host string) *app {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		panic(err)
	}
	static, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	return &app{
		host: host, token: hex.EncodeToString(key[:]), ctx: ctx, stop: stop, last: time.Now(),
		files: http.FileServer(http.FS(static)), state: status{State: "idle"},
	}
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; connect-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	if r.Host != a.host {
		http.Error(w, "Invalid host", http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		switch r.URL.Path {
		case "/", "/index.html", "/app.js", "/style.css", "/mark.svg", "/demo.js", "/inspect.js":
			a.files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+a.host ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Session")), []byte(a.token)) != 1 {
		http.Error(w, "Invalid session", http.StatusForbidden)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	send := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	fail := func(code int, err string) { w.WriteHeader(code); send(map[string]string{"error": err}) }

	a.mu.Lock()
	a.last = time.Now()
	s, snapshot := a.state, a.current
	a.mu.Unlock()

	switch r.URL.Path {
	case "/api/state":
		send(s)
	case "/api/report":
		if snapshot == nil {
			fail(404, "No report")
			return
		}
		send(snapshot)
	case "/api/suggest":
		send(platform.Suggest())
	case "/api/pick":
		a.mu.Lock()
		if a.picking {
			a.mu.Unlock()
			fail(409, "Picker already open")
			return
		}
		a.picking = true
		a.mu.Unlock()
		path, err := platform.Pick()
		a.mu.Lock()
		a.picking = false
		a.last = time.Now()
		a.mu.Unlock()
		if err != nil {
			fail(400, err.Error())
			return
		}
		send(path)
	case "/api/scan":
		var body struct{ Roots []string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072)).Decode(&body) != nil || len(body.Roots) < 1 || len(body.Roots) > 64 {
			fail(400, "Choose 1–64 local folders")
			return
		}
		var roots []string
		for _, p := range body.Roots {
			path, err := platform.Local(p)
			if err != nil {
				fail(400, fmt.Sprintf("%s — %s", p, err))
				return
			}
			roots = append(roots, path)
		}
		if !a.start(roots) {
			fail(409, "Scan already running")
			return
		}
		send(true)
	case "/api/cancel":
		a.mu.Lock()
		if a.cancel != nil {
			a.cancel()
		}
		a.mu.Unlock()
		send(true)
	case "/api/quit":
		send(true)
		a.stop()
	default:
		fail(404, "Unknown action")
	}
}

func (a *app) start(roots []string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		return false
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.state = status{State: "running", Progress: scan.Progress{Phase: "walk"}}
	go func() {
		defer cancel()
		report, err := scan.Run(ctx, roots, func(p scan.Progress) {
			a.mu.Lock()
			a.state.Progress = p
			a.mu.Unlock()
		})
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancel = nil
		a.last = time.Now()
		switch {
		case ctx.Err() != nil || errors.Is(err, context.Canceled):
			a.state.State = "cancelled"
		case err != nil:
			a.state = status{State: "error", Error: err.Error()}
		default:
			a.current = &result{Roots: roots, Finished: time.Now(), Report: report}
			a.state.State = "done"
		}
	}()
	return true
}

func (a *app) expire() {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			a.mu.Lock()
			expired := !a.picking && a.cancel == nil && time.Since(a.last) > 5*time.Minute
			a.mu.Unlock()
			if expired {
				a.stop()
				return
			}
		}
	}
}

func openBrowser(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "windows":
		name = "rundll32.exe"
		args = []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		name = "open"
	}
	return exec.Command(name, args...).Start()
}

func main() {
	noBrowser := flag.Bool("no-browser", false, "print the local URL without opening a browser")
	v := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *v {
		fmt.Println(version)
		return
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := newApp(ctx, stop, listener.Addr().String())
	url := "http://" + a.host + "/#" + a.token
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	go a.expire()
	fmt.Println(url)
	if !*noBrowser {
		if err := openBrowser(url); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	<-stopped
}
