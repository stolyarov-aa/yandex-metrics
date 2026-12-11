package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/stolyarov-aa/yandex-metrics/internal/handler"
	"github.com/stolyarov-aa/yandex-metrics/internal/repository"
	"github.com/stolyarov-aa/yandex-metrics/internal/server/middleware"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"
	"github.com/stolyarov-aa/yandex-metrics/internal/storage"
)

func New(
	host string, store repository.MemStorageIntf, file *storage.FileStorage, storeIntervalSec int) (*Server, error) {
	if host == "" {
		host = "localhost:8080"
	}

	if err := service.ValidateHost(host); err != nil {
		return nil, err
	}

	if store == nil {
		return nil, errors.New("хранилище не передано")
	}

	interval := time.Duration(storeIntervalSec) * time.Second

	if interval <= 0 && file != nil {
		store = &fileMemStorage{store: store, file: file}
	}

	return &Server{
		host:      host,
		store:     store,
		file:      file,
		interval:  interval,
		syncWrite: interval <= 0 && file != nil,
	}, nil
}

type Server struct {
	host      string
	store     repository.MemStorageIntf
	file      *storage.FileStorage
	interval  time.Duration
	syncWrite bool
}

func (s *Server) save() {
	if s.file == nil {
		return
	}
	if err := s.file.Save(); err != nil {
		log.Printf("сохранение не удалось: %v", err)
	}
}

func (s *Server) saveByInterval(ctx context.Context) func() {
	if s.file == nil || s.interval <= 0 {
		return func() {}
	}

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.save()
			case <-ctx.Done():
				return
			case <-done:
				return
			}
		}
	}()

	var stopOnce sync.Once
	return func() {
		stopOnce.Do(func() { close(done) })
	}
}

func (s *Server) createRouter() http.Handler {
	hub := handler.NewHandlerHub(s.store)

	r := chi.NewRouter()

	r.Use(middleware.MiddlewareLogger)
	r.Use(middleware.MiddlewareDecompressRequest)
	r.Use(middleware.MiddlewareCompressResponse)

	r.Get("/", hub.GetAllMetricsHandler)
	r.Get("/value/{type}/{name}", hub.GetMetricHandler)
	r.Post("/update/{type}/{name}/{value}", hub.UpdateMetricHandler)
	r.Post("/update", hub.UpdateMetricJSONHandler)
	r.Post("/update/", hub.UpdateMetricJSONHandler)
	r.Post("/value", hub.GetMetricJSONHandler)
	r.Post("/value/", hub.GetMetricJSONHandler)

	return r
}

func (s *Server) Run(ctx context.Context) {
	fmt.Printf("Server starting on: %s\n", s.host)

	if ctx == nil {
		ctx = context.Background()
	}

	srv := &http.Server{
		Addr:    s.host,
		Handler: s.createRouter(),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown: %v", err)
		}
	}()

	stopSaveByInterval := s.saveByInterval(ctx)

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}

	stopSaveByInterval()
	s.save()
}

type fileMemStorage struct {
	store repository.MemStorageIntf
	file  *storage.FileStorage
}

func (s *fileMemStorage) saveToFile() error {
	if err := s.file.Save(); err != nil {
		log.Printf("синхронное сохранение не удалось: %v", err)
	}
	return nil
}

func (s *fileMemStorage) SetGaugeMetric(name string, value float64) error {
	if err := s.store.SetGaugeMetric(name, value); err != nil {
		return err
	}
	return s.saveToFile()
}

func (s *fileMemStorage) AddCounterMetric(name string, value int64) error {
	if err := s.store.AddCounterMetric(name, value); err != nil {
		return err
	}
	return s.saveToFile()
}

func (s *fileMemStorage) GetGaugeMetric(name string) (float64, bool) {
	return s.store.GetGaugeMetric(name)
}

func (s *fileMemStorage) GetCounterMetric(name string) (int64, bool) {
	return s.store.GetCounterMetric(name)
}

func (s *fileMemStorage) GetAllGaugeMetrics() map[string]float64 {
	return s.store.GetAllGaugeMetrics()
}

func (s *fileMemStorage) GetAllCounterMetrics() map[string]int64 {
	return s.store.GetAllCounterMetrics()
}
