package agent

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testServer struct {
	*httptest.Server
	mu      sync.Mutex
	paths   []string
	bodies  []string
	jsonCTs []bool
	gzipEnc []bool
}

func newTestServer(t *testing.T, status int) *testServer {
	t.Helper()
	ts := &testServer{}
	ts.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader := io.Reader(r.Body)
		isGzip := strings.Contains(r.Header.Get("Content-Encoding"), "gzip")
		if isGzip {
			zr, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, "bad gzip", http.StatusBadRequest)
				return
			}
			defer zr.Close()
			reader = zr
		}
		body, _ := io.ReadAll(reader)
		ts.mu.Lock()
		ts.paths = append(ts.paths, r.URL.Path)
		ts.bodies = append(ts.bodies, string(body))
		ts.jsonCTs = append(ts.jsonCTs, r.Header.Get("Content-Type") == "application/json")
		ts.gzipEnc = append(ts.gzipEnc, isGzip)
		ts.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func (ts *testServer) Paths() []string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]string(nil), ts.paths...)
}

func (ts *testServer) Bodies() []string {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]string(nil), ts.bodies...)
}

func (ts *testServer) GzipEncodings() []bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]bool(nil), ts.gzipEnc...)
}

func TestNew(t *testing.T) {
	type want struct {
		err            bool
		serverAddr     string
		pollInterval   time.Duration
		reportInterval time.Duration
	}
	tests := []struct {
		name           string
		serverAddr     string
		pollInterval   int
		reportInterval int
		want           want
	}{
		{
			name: "значения по умолчанию",
			want: want{
				serverAddr:     "http://localhost:8080",
				pollInterval:   2 * time.Second,
				reportInterval: 10 * time.Second,
			},
		},
		{
			name:           "валидные параметры",
			serverAddr:     "127.0.0.1:9090",
			pollInterval:   5,
			reportInterval: 20,
			want: want{
				serverAddr:     "http://127.0.0.1:9090",
				pollInterval:   5 * time.Second,
				reportInterval: 20 * time.Second,
			},
		},
		{
			name:           "отрицательный pollInterval",
			pollInterval:   -1,
			reportInterval: 10,
			want:           want{err: true},
		},
		{
			name:           "отрицательный reportInterval",
			pollInterval:   2,
			reportInterval: -1,
			want:           want{err: true},
		},
		{
			name:       "некорректный адрес",
			serverAddr: "localhost:abc",
			want:       want{err: true},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a, err := New(test.serverAddr, test.pollInterval, test.reportInterval)

			if test.want.err {
				assert.Error(t, err)
				assert.Nil(t, a)
				return
			}
			require.NoError(t, err)

			assert.Equal(t, test.want.serverAddr, a.serverAddr)
			assert.Equal(t, test.want.pollInterval, a.pollInterval)
			assert.Equal(t, test.want.reportInterval, a.reportInterval)
			assert.NotNil(t, a.store)
			require.NotNil(t, a.httpClient)
			assert.NotZero(t, a.httpClient.Timeout)
		})
	}
}

func TestGetMetrics(t *testing.T) {
	type want struct {
		pollCount int64
	}
	tests := []struct {
		name  string
		polls int
		want  want
	}{
		{
			name:  "один опрос",
			polls: 1,
			want:  want{pollCount: 1},
		},
		{
			name:  "три опроса",
			polls: 3,
			want:  want{pollCount: 3},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a, err := New("localhost:8080", 1, 1)
			require.NoError(t, err)

			for i := 0; i < test.polls; i++ {
				a.getMetrics()
			}

			count, ok := a.store.GetCounterMetric("PollCount")
			require.True(t, ok, "нет метрики PollCount")
			assert.Equal(t, test.want.pollCount, count)

			rnd, ok := a.store.GetGaugeMetric("RandomValue")
			require.True(t, ok, "нет метрики RandomValue")
			assert.GreaterOrEqual(t, rnd, 0.0)
			assert.Less(t, rnd, 1.0)

			heapAlloc, ok := a.store.GetGaugeMetric("HeapAlloc")
			require.True(t, ok, "нет метрики HeapAlloc")
			assert.Positive(t, heapAlloc)
		})
	}
}

func TestSend(t *testing.T) {
	type want struct {
		updates int
		metrics int
	}
	tests := []struct {
		name     string
		gauges   map[string]float64
		counters map[string]int64
		want     want
	}{
		{
			name:     "gauge и counter",
			gauges:   map[string]float64{"TestGauge": 42},
			counters: map[string]int64{"TestCounter": 10},
			want:     want{updates: 1, metrics: 2},
		},
		{
			name:   "дробный gauge",
			gauges: map[string]float64{"Frac": 0.125},
			want:   want{updates: 1, metrics: 1},
		},
		{
			name: "пустое хранилище",
			want: want{updates: 0, metrics: 0},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			srv := newTestServer(t, http.StatusOK)
			a, err := New(srv.Listener.Addr().String(), 1, 1)
			require.NoError(t, err)

			for name, v := range test.gauges {
				require.NoError(t, a.store.SetGaugeMetric(name, v))
			}
			for name, v := range test.counters {
				require.NoError(t, a.store.AddCounterMetric(name, v))
			}

			a.send()

			assert.Equal(t, test.want.updates, len(srv.Paths()))
			if test.want.updates > 0 {
				assert.Equal(t, "/update", srv.Paths()[0])
				assert.True(t, srv.jsonCTs[0])
				assert.True(t, srv.gzipEnc[0], "тело запроса должно отправляться в gzip")

				var batch []struct {
					ID    string   `json:"id"`
					MType string   `json:"type"`
					Delta *int64   `json:"delta"`
					Value *float64 `json:"value"`
				}
				require.NoError(t, json.Unmarshal([]byte(srv.bodies[0]), &batch))
				assert.Len(t, batch, test.want.metrics)
			}
		})
	}
}

func TestSend_CounterDelta(t *testing.T) {
	srv := newTestServer(t, http.StatusOK)
	a, err := New(srv.Listener.Addr().String(), 1, 1)
	require.NoError(t, err)

	require.NoError(t, a.store.AddCounterMetric("PollCount", 1))
	a.send()

	require.NoError(t, a.store.AddCounterMetric("PollCount", 1))
	a.send()

	var total int64
	for _, body := range srv.Bodies() {
		var batch []struct {
			ID    string `json:"id"`
			MType string `json:"type"`
			Delta *int64 `json:"delta"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &batch))
		for _, m := range batch {
			if m.ID == "PollCount" && m.MType == "counter" && m.Delta != nil {
				total += *m.Delta
			}
		}
	}
	assert.Equal(t, int64(2), total, "сумма дельт должна равняться числу инкрементов (по 1), а не абсолютному значению")
}

func TestSend_GzipOnWire(t *testing.T) {
	var rawBody atomic.Value

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rawBody.Store(string(body))
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	a, err := New(strings.TrimPrefix(ts.URL, "http://"), 1, 1)
	require.NoError(t, err)
	require.NoError(t, a.store.SetGaugeMetric("G", 1.5))

	a.send()

	raw, _ := rawBody.Load().(string)
	require.NotEmpty(t, raw)

	var probe any
	err = json.Unmarshal([]byte(raw), &probe)
	assert.Error(t, err, "тело должно быть сжато (не JSON)")

	zr, err := gzip.NewReader(strings.NewReader(raw))
	require.NoError(t, err)
	defer zr.Close()

	var batch []struct {
		ID    string   `json:"id"`
		Value *float64 `json:"value"`
	}
	require.NoError(t, json.NewDecoder(zr).Decode(&batch))
	require.Len(t, batch, 1)
	assert.Equal(t, "G", batch[0].ID)
	require.NotNil(t, batch[0].Value)
	assert.InDelta(t, 1.5, *batch[0].Value, 1e-9)
}

func TestRun(t *testing.T) {
	type want struct {
		requests bool
	}
	tests := []struct {
		name           string
		serverDown     bool
		pollInterval   time.Duration
		reportInterval time.Duration
		want           want
	}{
		{
			name:           "отправляет метрики и останавливается",
			pollInterval:   20 * time.Millisecond,
			reportInterval: 100 * time.Millisecond,
			want:           want{requests: true},
		},
		{
			name:           "останавливается при недоступном сервере",
			serverDown:     true,
			pollInterval:   20 * time.Millisecond,
			reportInterval: 50 * time.Millisecond,
			want:           want{requests: false},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			srv := newTestServer(t, http.StatusOK)
			if test.serverDown {
				srv.Close()
			}
			a, err := New(srv.Listener.Addr().String(), 1, 1)
			require.NoError(t, err)

			a.pollInterval = test.pollInterval
			a.reportInterval = test.reportInterval

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			done := make(chan struct{})
			go func() {
				a.Run(ctx)
				close(done)
			}()

			if test.want.requests {
				require.Eventually(t, func() bool {
					return len(srv.Paths()) > 0 && srv.Paths()[0] == "/update"
				}, 2*time.Second, 10*time.Millisecond, "агент не отправил метрики")
			} else {
				time.Sleep(3 * test.reportInterval)
			}

			cancel()

			select {
			case <-done:
			case <-time.After(2 * time.Second):
				require.Fail(t, "агент не остановился после отмены контекста")
			}
		})
	}
}
