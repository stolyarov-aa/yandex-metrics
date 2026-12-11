package storage

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"sync"

	model "github.com/stolyarov-aa/yandex-metrics/internal/model"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"
)

type memStorer interface {
	SetGaugeMetric(name string, value float64) error
	GetGaugeMetric(name string) (float64, bool)
	AddCounterMetric(name string, value int64) error
	GetCounterMetric(name string) (int64, bool)
	GetAllGaugeMetrics() map[string]float64
	GetAllCounterMetrics() map[string]int64
}

type counterStorer interface {
	SetCounterMetric(name string, value int64) error
}

type FileStorage struct {
	store memStorer
	path  string
	mu    sync.Mutex
}

func NewFileStorage(store memStorer, path string) *FileStorage {
	if store == nil {
		store = NewMemStorage()
	}
	return &FileStorage{
		store: store,
		path:  path,
	}
}

func (fs *FileStorage) Path() string {
	return fs.path
}

func (fs *FileStorage) SetGaugeMetric(name string, value float64) error {
	return fs.store.SetGaugeMetric(name, value)
}

func (fs *FileStorage) GetGaugeMetric(name string) (float64, bool) {
	return fs.store.GetGaugeMetric(name)
}

func (fs *FileStorage) AddCounterMetric(name string, value int64) error {
	return fs.store.AddCounterMetric(name, value)
}

func (fs *FileStorage) GetCounterMetric(name string) (int64, bool) {
	return fs.store.GetCounterMetric(name)
}

func (fs *FileStorage) GetAllGaugeMetrics() map[string]float64 {
	return fs.store.GetAllGaugeMetrics()
}

func (fs *FileStorage) GetAllCounterMetrics() map[string]int64 {
	return fs.store.GetAllCounterMetrics()
}

func (fs *FileStorage) SetCounterMetric(name string, value int64) error {
	if cs, ok := fs.store.(counterStorer); ok {
		return cs.SetCounterMetric(name, value)
	}
	log.Printf("внутреннее хранилище не поддерживает SetCounterMetric")
	return nil
}

func (fs *FileStorage) Save() error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	metrics := fs.snapshot()

	buf := &bytes.Buffer{}
	if err := service.JSONMarshal(buf, metrics); err != nil {
		return fmt.Errorf("сериализация метрик: %w", err)
	}
	data := buf.Bytes()

	tmpPath := fs.path + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("создание временного файла %s: %w", tmpPath, err)
	}

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("запись в %s: %w", tmpPath, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("синхронизация %s: %w", tmpPath, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("закрытие %s: %w", tmpPath, err)
	}

	if err := os.Rename(tmpPath, fs.path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("переименование %s -> %s: %w", tmpPath, fs.path, err)
	}

	return nil
}

func (fs *FileStorage) Load() error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	data, err := os.ReadFile(fs.path)
	if err != nil {
		return fmt.Errorf("чтение файла %s: %w", fs.path, err)
	}

	metrics := []model.Metrics{}
	if err := service.JSONUnmarshal(data, &metrics); err != nil {
		return fmt.Errorf("парсинг файла %s: %w", fs.path, err)
	}

	for _, m := range metrics {
		switch m.MType {
		case model.Gauge:
			if m.Value != nil {
				if err := fs.store.SetGaugeMetric(m.ID, *m.Value); err != nil {
					return err
				}
			}
		case model.Counter:
			if m.Delta != nil {
				if err := fs.SetCounterMetric(m.ID, *m.Delta); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("неизвестный тип метрики %q (id=%s)", m.MType, m.ID)
		}
	}

	return nil
}

func (fs *FileStorage) snapshot() []model.Metrics {
	metrics := make([]model.Metrics, 0)

	for name, v := range fs.GetAllGaugeMetrics() {
		val := v
		metrics = append(metrics, model.Metrics{
			ID:    name,
			MType: model.Gauge,
			Value: &val,
		})
	}
	for name, v := range fs.GetAllCounterMetrics() {
		d := v
		metrics = append(metrics, model.Metrics{
			ID:    name,
			MType: model.Counter,
			Delta: &d,
		})
	}

	return metrics
}
