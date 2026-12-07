package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/stolyarov-aa/yandex-metrics/internal/service"
)

var contentTypes = []string{
	"application/json",
	"text/html",
}

type gzipResponse struct {
	http.ResponseWriter
	gw       *gzip.Writer
	status   int
	resolved bool
}

func (w *gzipResponse) resolve() {
	if w.resolved {
		return
	}
	w.resolved = true

	if hasGzipType(w.Header().Get("Content-Type")) {
		w.gw = service.GzipWriter(w.ResponseWriter)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *gzipResponse) WriteHeader(statusCode int) {
	if w.resolved {
		return
	}
	w.status = statusCode
}

func (w *gzipResponse) Write(data []byte) (int, error) {
	w.resolve()

	dst := io.Writer(w.ResponseWriter)
	if w.gw != nil {
		dst = w.gw
	}
	return dst.Write(data)
}

func (w *gzipResponse) close() {
	w.resolve()
	if w.gw != nil {
		w.gw.Close()
	}
}

func hasGzipType(contentType string) bool {
	for _, t := range contentTypes {
		if strings.HasPrefix(contentType, t) {
			return true
		}
	}
	return false
}

func MiddlewareDecompressRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Content-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}

		zr, err := service.GzipReader(r.Body)
		if err != nil {
			http.Error(w, "ошибка при получении gzip", http.StatusBadRequest)
			return
		}
		defer zr.Close()

		r.Body = zr
		r.ContentLength = -1

		next.ServeHTTP(w, r)
	})
}

func MiddlewareCompressResponse(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}

		gz := &gzipResponse{ResponseWriter: w, status: http.StatusOK}
		defer gz.close()

		next.ServeHTTP(gz, r)
	})
}