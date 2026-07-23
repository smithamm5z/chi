package middleware

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Logger is a middleware that logs the start and end of each request, along
// with some useful data about what was requested, what the response status was,
// and how long it took to return. When standard output is a TTY, Logger will
// print in color, otherwise it will print in black and white.
//
// Logger has been deprecated in favor of RequestLogger.
func Logger(next http.Handler) http.Handler {
	return RequestLogger(&DefaultLogFormatter{Logger: DefaultLogger, NoColor: false})(next)
}

// RequestLogger is a middleware that logs the start and end of each request, along
// with some useful data about what was requested, what the response status was,
// and how long it took to return.
func RequestLogger(f LogFormatter) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fn := func(w http.ResponseWriter, r *http.Request) {
			entry := &onceWriterLogEntry{LogEntry: f.NewLogEntry(r)}
			ww := NewWrapResponseWriter(w, r.ProtoMajor)

			t1 := time.Now()
			defer func() {
				status := ww.Status()
				var extra interface{}
				if r.Context().Err() != nil {
					extra = r.Context().Err()
					if status == 0 || status == http.StatusOK {
						status = 499
					}
				}
				entry.Write(status, ww.BytesWritten(), ww.Header(), time.Since(t1), extra)
			}()

			next.ServeHTTP(ww, r.WithContext(context.WithValue(r.Context(), LogEntryCtxKey, entry)))
		}
		return http.HandlerFunc(fn)
	}
}

type onceWriterLogEntry struct {
	LogEntry
	once sync.Once
}

func (o *onceWriterLogEntry) Write(status, bytes int, header http.Header, elapsed time.Duration, extra interface{}) {
	o.once.Do(func() {
		o.LogEntry.Write(status, bytes, header, elapsed, extra)
	})
}

func (o *onceWriterLogEntry) Panic(v interface{}, stack []byte) {
	o.once.Do(func() {
		o.LogEntry.Panic(v, stack)
	})
}

// LogFormatter initiates the beginning of a new log entry per request.
// See DefaultLogFormatter for an example implementation.
type LogFormatter interface {
	NewLogEntry(r *http.Request) LogEntry
}

// LogEntry records the lifecycle of a request.
type LogEntry interface {
	Write(status, bytes int, header http.Header, elapsed time.Duration, extra interface{})
	Panic(v interface{}, stack []byte)
}

// GetLogEntry returns the in-context LogEntry for a request.
func GetLogEntry(r *http.Request) LogEntry {
	entry, _ := r.Context().Value(LogEntryCtxKey).(LogEntry)
	return entry
}

// WithLogEntry sets the in-context LogEntry for a request.
func WithLogEntry(r *http.Request, entry LogEntry) *http.Request {
	r = r.WithContext(context.WithValue(r.Context(), LogEntryCtxKey, entry))
	return r
}

// LoggerCtxKey is the context.Context key to store the request log entry.
// Deprecated: Use LogEntryCtxKey instead.
var LoggerCtxKey = LogEntryCtxKey

// LogEntryCtxKey is the context.Context key to store the request log entry.
var LogEntryCtxKey = &contextKey{"LogEntry"}

// DefaultLogFormatter is a simple logger that prints to a Logger interface
type DefaultLogFormatter struct {
	Logger  FormatLogger
	NoColor bool
}

// NewLogEntry creates a new LogEntry for the request.
func (l *DefaultLogFormatter) NewLogEntry(r *http.Request) LogEntry {
	useColor := !l.NoColor
	entry := &defaultLogEntry{
		DefaultLogFormatter: l,
		request:             r,
		buf:                 &bytes.Buffer{},
	}

	reqID := GetReqID(r.Context())
	if reqID != "" {
		cWrite(entry.buf, useColor, nYellow, "[%s] ", reqID)
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}

	cWrite(entry.buf, useColor, nCyan, "\"")
	cWrite(entry.buf, useColor, bMagenta, "%s ", r.Method)
	cWrite(entry.buf, useColor, nCyan, "%s://%s%s %s\"", scheme, r.Host, r.RequestURI, r.Proto)

	entry.buf.WriteString(" from ")
	entry.buf.WriteString(r.RemoteAddr)
	entry.buf.WriteString(" - ")

	return entry
}

type defaultLogEntry struct {
	*DefaultLogFormatter
	request *http.Request
	buf     *bytes.Buffer
}

func (l *defaultLogEntry) Write(status, bytes int, header http.Header, elapsed time.Duration, extra interface{}) {
	useColor := !l.NoColor

	switch {
	case status < 200:
		cWrite(l.buf, useColor, nBlue, "%03d", status)
	case status < 300:
		cWrite(l.buf, useColor, nGreen, "%03d", status)
	case status < 400:
		cWrite(l.buf, useColor, nCyan, "%03d", status)
	case status < 500:
		cWrite(l.buf, useColor, nYellow, "%03d", status)
	default:
		cWrite(l.buf, useColor, nRed, "%03d", status)
	}

	cWrite(l.buf, useColor, nBlue, " %dB", bytes)

	l.buf.WriteString(" in ")
	if elapsed < time.Millisecond {
		cWrite(l.buf, useColor, nMagenta, "%s", elapsed)
	} else if elapsed < 5*time.Second {
		cWrite(l.buf, useColor, nYellow, "%s", elapsed)
	} else {
		cWrite(l.buf, useColor, bRed, "%s", elapsed)
	}

	if extra != nil {
		cWrite(l.buf, useColor, nRed, " | %v", extra)
	}

	l.Logger.Print(l.buf.String())
}

func (l *defaultLogEntry) Panic(v interface{}, stack []byte) {
	l.Write(500, 0, nil, 0, v)
}

// Helper methods used by the default writer
type FormatLogger interface {
	Print(v ...interface{})
}

// DefaultLogger is used by Logger middleware and writes to os.Stdout
var DefaultLogger = log.New(os.Stdout, "", log.LstdFlags)

// Color codes
const (
	nBlack = iota + 30
	nRed
	nGreen
	nYellow
	nBlue
	nMagenta
	nCyan
	nWhite
)

const (
	bBlack = iota + 90
	bRed
	bGreen
	bYellow
	bBlue
	bMagenta
	bCyan
	bWhite
)

func cWrite(buf *bytes.Buffer, useColor bool, color int, format string, args ...interface{}) {
	if useColor {
		buf.WriteString(fmt.Sprintf("\x1b[%dm", color))
	}
	buf.WriteString(fmt.Sprintf(format, args...))
	if useColor {
		buf.WriteString("\x1b[0m")
	}
}
