package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() interface{} {
		return gzip.NewWriter(io.Discard)
	},
}

// gzipResponseWriter decides on the first header write whether to compress,
// because only then the handler has set the status and Content-Type.
type gzipResponseWriter struct {
	http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
}

func (g *gzipResponseWriter) WriteHeader(statusCode int) {
	if !g.wroteHeader {
		g.wroteHeader = true
		if isCompressible(statusCode, g.Header()) {
			g.Header().Set("Content-Encoding", "gzip")
			g.Header().Del("Content-Length")
			g.writer = gzipWriterPool.Get().(*gzip.Writer)
			g.writer.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(statusCode)
}

func isCompressible(statusCode int, header http.Header) bool {
	switch statusCode {
	case http.StatusNoContent, http.StatusNotModified, http.StatusPartialContent:
		return false
	}
	contentType := header.Get("Content-Type")
	isRasterImage := strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "image/svg")
	return !isRasterImage && header.Get("Content-Encoding") == ""
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.writer == nil {
		return g.ResponseWriter.Write(b)
	}
	return g.writer.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.writer != nil {
		g.writer.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipResponseWriter) close() {
	if g.writer != nil {
		g.writer.Close()
		gzipWriterPool.Put(g.writer)
	}
}

func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}

		// WebSocket upgrades and SSE streams must not be gzip-wrapped:
		// WebSocket needs http.Hijacker; SSE needs http.Flusher and cannot
		// buffer — gzip buffering would delay or drop events entirely.
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			next.ServeHTTP(w, r)
			return
		}
		if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Add("Vary", "Accept-Encoding")

		grw := &gzipResponseWriter{ResponseWriter: w}
		next.ServeHTTP(grw, r)
		grw.close()
	})
}
