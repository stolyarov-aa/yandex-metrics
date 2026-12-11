package middleware

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const echoBody = `{"id":"test","value":42}`

func gzipBody(t *testing.T, body string) io.Reader {
	t.Helper()

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write([]byte(body)); err != nil {
		t.Fatalf("не удалось записать gzip-тело: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("не удалось закрыть gzip-поток: %v", err)
	}
	return &buf
}

func TestMiddlewareDecompressRequest(t *testing.T) {
	t.Parallel()

	echoHandler := MiddlewareDecompressRequest(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write(body)
	}))

	tests := []struct {
		name            string
		contentEncoding string
		body            io.Reader
		wantStatus      int
		wantBody        string
		emptyBody       bool
	}{
		{
			name:            "gzip-тело распаковывается",
			contentEncoding: "gzip",
			body:            gzipBody(t, `{"id":"test","type":"gauge","value":1.5}`),
			wantStatus:      http.StatusOK,
			wantBody:        `{"id":"test","type":"gauge","value":1.5}`,
		},
		{
			name:       "без заголовка — тело как есть",
			body:       strings.NewReader("plain body"),
			wantStatus: http.StatusOK,
			wantBody:   "plain body",
		},
		{
			name:            "битый gzip-поток — 400",
			contentEncoding: "gzip",
			body:            strings.NewReader("не gzip"),
			wantStatus:      http.StatusBadRequest,
			wantBody:        "ошибка при получении gzip\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodPost, "/test", tt.body)
			if tt.contentEncoding != "" {
				req.Header.Set("Content-Encoding", tt.contentEncoding)
			}

			w := httptest.NewRecorder()
			echoHandler.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("ожидался статус %d, получен %d (Body: %s)", tt.wantStatus, w.Code, w.Body.String())
			}
			if tt.emptyBody {
				if w.Body.Len() != 0 {
					t.Errorf("ожидалось пустое тело, получено '%s'", w.Body.String())
				}
				return
			}
			if w.Body.String() != tt.wantBody {
				t.Errorf("ожидалось тело '%s', получено '%s'", tt.wantBody, w.Body.String())
			}
		})
	}
}

func TestMiddlewareCompressResponse(t *testing.T) {
	t.Parallel()

	echoHandler := MiddlewareCompressResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("X-Content-Type"); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, echoBody)
	}))

	tests := []struct {
		name           string
		acceptEncoding string
		contentType    string
		wantStatus     int
		wantEncoding   string
	}{
		{
			name:           "json + Accept-Encoding gzip — сжат",
			acceptEncoding: "gzip",
			contentType:    "application/json",
			wantStatus:     http.StatusOK,
			wantEncoding:   "gzip",
		},
		{
			name:           "html + составной Accept-Encoding — сжат",
			acceptEncoding: "gzip, deflate",
			contentType:    "text/html; charset=utf-8",
			wantStatus:     http.StatusOK,
			wantEncoding:   "gzip",
		},
		{
			name:           "text/plain — не сжат",
			acceptEncoding: "gzip",
			contentType:    "text/plain",
			wantStatus:     http.StatusOK,
		},
		{
			name:        "без Accept-Encoding — не сжат",
			contentType: "application/json",
			wantStatus:  http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodPost, "/test", nil)
			if tt.acceptEncoding != "" {
				req.Header.Set("Accept-Encoding", tt.acceptEncoding)
			}
			if tt.contentType != "" {
				req.Header.Set("X-Content-Type", tt.contentType)
			}

			w := httptest.NewRecorder()
			echoHandler.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("ожидался статус %d, получен %d (Body: %s)", tt.wantStatus, w.Code, w.Body.String())
			}

			if tt.wantEncoding == "" {
				if enc := w.Header().Get("Content-Encoding"); enc != "" {
					t.Errorf("ожидалось отсутствие Content-Encoding, получено '%s'", enc)
				}
				if w.Body.String() != echoBody {
					t.Errorf("ожидалось тело '%s', получено '%s'", echoBody, w.Body.String())
				}
				return
			}

			if enc := w.Header().Get("Content-Encoding"); !strings.Contains(enc, tt.wantEncoding) {
				t.Errorf("ожидался Content-Encoding '%s', получен '%s'", tt.wantEncoding, enc)
			}

			zr, err := gzip.NewReader(w.Body)
			if err != nil {
				t.Fatalf("тело ответа не распаковывается как gzip: %v", err)
			}
			defer zr.Close()

			body, err := io.ReadAll(zr)
			if err != nil {
				t.Fatalf("не удалось прочитать gzip-тело: %v", err)
			}
			if string(body) != echoBody {
				t.Errorf("ожидалось тело '%s', получено '%s'", echoBody, string(body))
			}
		})
	}
}

func TestMiddlewareCompressResponse_EmptyHandler(t *testing.T) {
	t.Parallel()

	handler := MiddlewareCompressResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ожидался статус 200, получен %d", w.Code)
	}
	if enc := w.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("для пустого тела ожидалось отсутствие Content-Encoding, получено '%s'", enc)
	}
}

func TestMiddlewareCompressResponse_ErrTextPlain(t *testing.T) {
	t.Parallel()

	handler := MiddlewareCompressResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "метрика не найдена", http.StatusNotFound)
	}))

	req := httptest.NewRequest(http.MethodPost, "/value", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("ожидался статус %d, получен %d (Body: %s)", http.StatusNotFound, w.Code, w.Body.String())
	}
	if enc := w.Header().Get("Content-Encoding"); enc != "" {
		t.Errorf("для text/plain ожидалось отсутствие Content-Encoding, получено '%s'", enc)
	}
	if !strings.Contains(w.Body.String(), "метрика не найдена") {
		t.Errorf("в теле ответа нет сообщения об ошибке: '%s'", w.Body.String())
	}
}
