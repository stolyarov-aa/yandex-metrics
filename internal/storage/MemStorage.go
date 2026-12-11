package storage

import (
	"sync"
)

type MemStorage struct {
	mu      sync.RWMutex
	gauge   map[string]float64
	counter map[string]int64
}

func NewMemStorage() *MemStorage {
	return &MemStorage{
		gauge:   make(map[string]float64),
		counter: make(map[string]int64),
	}
}

func (s *MemStorage) SetGaugeMetric(name string, value float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gauge[name] = value
	return nil
}

func (s *MemStorage) GetGaugeMetric(name string) (float64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.gauge[name]
	return value, ok
}

func (s *MemStorage) GetAllGaugeMetrics() map[string]float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	retVal := make(map[string]float64)
	for k, v := range s.gauge {
		retVal[k] = v
	}
	return retVal
}

func (s *MemStorage) AddCounterMetric(name string, value int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if val, ok := s.counter[name]; ok {
		s.counter[name] = val + value
	} else {
		s.counter[name] = value
	}
	return nil
}

func (s *MemStorage) GetCounterMetric(name string) (int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.counter[name]
	return value, ok
}

func (s *MemStorage) GetAllCounterMetrics() map[string]int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	retVal := make(map[string]int64)
	for k, v := range s.counter {
		retVal[k] = v
	}
	return retVal
}

func (s *MemStorage) SetCounterMetric(name string, value int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counter[name] = value
	return nil
}
