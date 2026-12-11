package storage

import (
	"path/filepath"
	"testing"
)

func TestFileStorage_SaveLoad(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "metrics.json")

	s := NewFileStorage(NewMemStorage(), path)
	s.SetGaugeMetric("gauge", 123.45)
	s.AddCounterMetric("counter", 10)
	s.AddCounterMetric("counter", 5)

	if err := s.Save(); err != nil {
		t.Fatalf("ошибка сохранения: %v", err)
	}

	loaded := NewFileStorage(NewMemStorage(), path)
	if err := loaded.Load(); err != nil {
		t.Fatalf("ошибка загрузки: %v", err)
	}

	gauge, ok := loaded.GetGaugeMetric("gauge")
	if !ok {
		t.Fatalf("метрика gauge не найдена")
	}
	if gauge != 123.45 {
		t.Errorf("ожидалось 123.45, получено %f", gauge)
	}

	counter, ok := loaded.GetCounterMetric("counter")
	if !ok {
		t.Fatalf("метрика counter не найдена")
	}
	if counter != 15 {
		t.Errorf("ожидалось 15, получено %d", counter)
	}
}

func TestFileStorage_LoadNoFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "no-file.json")
	s := NewFileStorage(NewMemStorage(), path)

	if err := s.Load(); err == nil {
		t.Errorf("ожидалась ошибка загрузки несуществующего файла")
	}
}
