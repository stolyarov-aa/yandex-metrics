package agent

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"time"

	models "github.com/stolyarov-aa/yandex-metrics/internal/model"
	"github.com/stolyarov-aa/yandex-metrics/internal/repository"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"
	"github.com/stolyarov-aa/yandex-metrics/internal/storage"
)

type Agent struct {
	store          repository.MemStorageIntf
	serverAddr     string
	pollInterval   time.Duration
	reportInterval time.Duration
	httpClient     *http.Client
	sent           map[string]int64
}

func New(serverAddr string, pollInterval int, reportInterval int) (*Agent, error) {
	if serverAddr == "" {
		serverAddr = "localhost:8080"
	}
	if pollInterval == 0 {
		pollInterval = 2
	}
	if reportInterval == 0 {
		reportInterval = 10
	}

	if err := service.ValidateHost(serverAddr); err != nil {
		return nil, err
	}

	if pollInterval <= 0 {
		return nil, fmt.Errorf("интервал pollInterval должен быть больше нуля")
	}

	if reportInterval <= 0 {
		return nil, fmt.Errorf("интервал reportInterval должен быть больше нуля")
	}

	a := &Agent{
		store:          storage.NewMemStorage(),
		serverAddr:     "http://" + serverAddr,
		pollInterval:   time.Duration(pollInterval) * time.Second,
		reportInterval: time.Duration(reportInterval) * time.Second,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		sent: make(map[string]int64),
	}
	return a, nil
}

func (a *Agent) Run(ctx context.Context) {
	a.store.AddCounterMetric("PollCount", 0)
	a.store.SetGaugeMetric("RandomValue", rand.Float64())

	go a.startPolling(ctx)

	ticker := time.NewTicker(a.reportInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Println("Агент остановлен")
			return
		case <-ticker.C:
			a.send()
		}
	}
}

func (a *Agent) startPolling(ctx context.Context) {
	ticker := time.NewTicker(a.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.getMetrics()
		}
	}
}

func (a *Agent) getMetrics() {
	rnd := rand.Float64()
	a.store.SetGaugeMetric("RandomValue", rnd)
	for _, m := range service.GetRuntimeMetrics() {
		a.store.SetGaugeMetric(m.Name, m.Value)
	}
	a.store.AddCounterMetric("PollCount", 1)
}

func (a *Agent) send() {
	metrics := []models.Metrics{}

	for name, value := range a.store.GetAllGaugeMetrics() {
		metrics = append(metrics, models.Metrics{ID: name, MType: "gauge", Value: &value})
	}
	for name, value := range a.store.GetAllCounterMetrics() {
		delta := value - a.sent[name]
		if delta == 0 {
			continue
		}
		metrics = append(metrics, models.Metrics{ID: name, MType: "counter", Delta: &delta})
	}

	if len(metrics) == 0 {
		return
	}

	var buf bytes.Buffer
	gw := service.GzipWriter(&buf)
	if err := service.JSONMarshal(gw, metrics); err != nil {
		log.Printf("Ошибка при сериализации метрик: %v", err)
		gw.Close()
		return
	}
	if err := gw.Close(); err != nil {
		log.Printf("Ошибка при сжатии метрик: %v", err)
		return
	}

	req, err := http.NewRequest(http.MethodPost, a.serverAddr+"/update", &buf)
	if err != nil {
		log.Printf("Ошибка при формировании запроса: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		log.Printf("Ошибка при отправке метрик: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("Сервер ответил статусом %d", resp.StatusCode)
		return
	}

	for _, m := range metrics {
		if m.MType == "counter" {
			name, _ := a.store.GetCounterMetric(m.ID)
			a.sent[m.ID] = name
		}
	}
	log.Printf("Отправлено метрик: %d", len(metrics))
}
