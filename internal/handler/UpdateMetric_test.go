package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stolyarov-aa/yandex-metrics/internal/repository"
	"github.com/stolyarov-aa/yandex-metrics/internal/storage"
)

func newTestRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Post("/update/{type}/{name}/{value}", func(w http.ResponseWriter, r *http.Request) {
		hub := &HandlerHub{
			store: storage.NewMemStorage(),
		}
		hub.UpdateMetricHandler(w, r)
	})
	return r
}

func TestUpdateMetricHandler_Gauge(t *testing.T) {
	t.Parallel()

	router := newTestRouter()

	tests := []struct {
		name        string
		metricName  string
		metricValue string
		wantStatus  int
	}{
		{"валидная gauge (float)", "test", "123.45", http.StatusOK},
		{"валидная gauge (int)", "test", "123", http.StatusOK},
		{"валидная gauge (отрицательная)", "test", "-1.5", http.StatusOK},
		{"пустое имя", "", "123", http.StatusNotFound},
		{"неверное значение", "test", "abc", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "/update/gauge/" + tt.metricName + "/" + tt.metricValue
			req := httptest.NewRequest(http.MethodPost, url, nil)
			req.Header.Set("Content-Type", "text/plain")

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("ожидался статус %d, получено %d (Body: %s)", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestUpdateMetricHandler_Counter(t *testing.T) {
	t.Parallel()

	router := newTestRouter()

	tests := []struct {
		name        string
		metricName  string
		metricValue string
		wantStatus  int
	}{
		{"валидный counter", "test", "123", http.StatusOK},
		{"counter с дробным значением", "test", "123.0", http.StatusBadRequest},
		{"пустое имя", "", "123", http.StatusNotFound},
		{"неверное значение", "test", "abc", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := "/update/counter/" + tt.metricName + "/" + tt.metricValue
			req := httptest.NewRequest(http.MethodPost, url, nil)
			req.Header.Set("Content-Type", "text/plain")

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("ожидался статус %d, получено %d (Body: %s)", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestUpdateMetricHandler_InvalidType(t *testing.T) {
	t.Parallel()

	router := newTestRouter()

	url := "/update/invalid/test/123"
	req := httptest.NewRequest(http.MethodPost, url, nil)
	req.Header.Set("Content-Type", "text/plain")

	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("ожидался статус %d, получено %d (Body: %s)", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

func newJSONTestRouter(store repository.MemStorageIntf) *chi.Mux {
	r := chi.NewRouter()
	hub := &HandlerHub{store: store}
	r.Post("/update", hub.UpdateMetricJSONHandler)
	return r
}

func TestUpdateMetricJSONHandler(t *testing.T) {
	t.Parallel()

	store := storage.NewMemStorage()
	router := newJSONTestRouter(store)

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"одиночный gauge", `{"id":"jg","type":"gauge","value":12.5}`, http.StatusOK},
		{"одиночный counter", `{"id":"jc","type":"counter","delta":5}`, http.StatusOK},
		{"массив метрик", `[{"id":"a1","type":"gauge","value":1},{"id":"a2","type":"counter","delta":2}]`, http.StatusOK},
		{"битый JSON", `{bad`, http.StatusBadRequest},
		{"неверный type", `{"id":"x","type":"wrong","value":1}`, http.StatusBadRequest},
		{"пустой id", `{"id":"","type":"gauge","value":1}`, http.StatusNotFound},
		{"gauge без value", `{"id":"x","type":"gauge"}`, http.StatusBadRequest},
		{"counter без delta", `{"id":"x","type":"counter"}`, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := post(tt.body)
			if w.Code != tt.wantStatus {
				t.Errorf("ожидался статус %d, получено %d (Body: %s)", tt.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestUpdateMetricJSONHandler_CounterAccumulates(t *testing.T) {
	t.Parallel()

	store := storage.NewMemStorage()
	router := newJSONTestRouter(store)

	post := func(body string) int {
		req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}

	if code := post(`{"id":"jc","type":"counter","delta":5}`); code != http.StatusOK {
		t.Fatalf("первый update: статус %d", code)
	}
	if code := post(`{"id":"jc","type":"counter","delta":3}`); code != http.StatusOK {
		t.Fatalf("второй update: статус %d", code)
	}

	v, ok := store.GetCounterMetric("jc")
	if !ok || v != 8 {
		t.Errorf("ожидалась сумма 8, получено %v (ok=%v)", v, ok)
	}
}

func TestUpdateMetricJSONHandler_GaugeStored(t *testing.T) {
	t.Parallel()

	store := storage.NewMemStorage()
	router := newJSONTestRouter(store)

	req := httptest.NewRequest(http.MethodPost, "/update", strings.NewReader(`{"id":"jg","type":"gauge","value":12.5}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("статус %d, тело %s", w.Code, w.Body.String())
	}
	v, ok := store.GetGaugeMetric("jg")
	if !ok || v != 12.5 {
		t.Errorf("значение не записано: %v (ok=%v)", v, ok)
	}
}
