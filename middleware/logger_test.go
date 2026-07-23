package middleware

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestLogger(t *testing.T) {
	var buf bytes.Buffer
	golog := log.New(&buf, "", 0)

	r := chi.NewRouter()
	r.Use(RequestLogger(&DefaultLogFormatter{Logger: golog, NoColor: true}))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello"))
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	res, err := http.Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	if !strings.Contains(buf.String(), "GET") {
		t.Errorf("expected log output to contain GET, got: %q", buf.String())
	}
}

func TestLogger_ContextCancellation_SingleLog(t *testing.T) {
	var buf bytes.Buffer
	golog := log.New(&buf, "", 0)

	r := chi.NewRouter()
	r.Use(RequestLogger(&DefaultLogFormatter{Logger: golog, NoColor: true}))

	r.Get("/cancel", func(w http.ResponseWriter, r *http.Request) {
		entry := GetLogEntry(r)
		if entry != nil {
			// Simulate a context watcher or shutdown hook logging the cancellation
			entry.Write(499, 0, nil, 0, context.Canceled)
		}
		w.WriteHeader(http.StatusOK)
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/cancel")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	// Count the number of log lines in buf
	logOutput := buf.String()
	lines := strings.Split(strings.TrimSpace(logOutput), "\n")
	if len(lines) != 1 {
		t.Errorf("expected exactly 1 log entry, got %d: %q", len(lines), logOutput)
	}
}

func TestLogger_ContextCancellation_Status499(t *testing.T) {
	var buf bytes.Buffer
	golog := log.New(&buf, "", 0)

	r := chi.NewRouter()
	r.Use(RequestLogger(&DefaultLogFormatter{Logger: golog, NoColor: true}))

	r.Get("/cancel", func(w http.ResponseWriter, r *http.Request) {
		// Create a canceled context
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		
		// Replace request context with the canceled one
		*r = *r.WithContext(ctx)
	})

	ts := httptest.NewServer(r)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/cancel")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	logOutput := buf.String()
	if !strings.Contains(logOutput, "499") {
		t.Errorf("expected log output to contain status 499, got: %q", logOutput)
	}
}
