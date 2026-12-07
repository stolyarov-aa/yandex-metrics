package handler

import (
	"fmt"
	"net/http"

	models "github.com/stolyarov-aa/yandex-metrics/internal/model"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"

	"github.com/go-chi/chi/v5"
)

func (h *HandlerHub) GetMetricHandler(w http.ResponseWriter, r *http.Request) {
	metricType := chi.URLParam(r, "type")
	metricName := chi.URLParam(r, "name")

	store := h.store

	switch metricType {
	case "counter":
		if v, ok := store.GetCounterMetric(metricName); ok {
			w.WriteHeader(http.StatusOK)
			fmt.Fprintf(w, "%d", v)
			return
		}
	case "gauge":
		if v, ok := store.GetGaugeMetric(metricName); ok {
			w.WriteHeader(http.StatusOK)
			fmt.Fprintf(w, "%g", v)
			return
		}
	default:
	}
	w.WriteHeader(http.StatusNotFound)
}

func (h *HandlerHub) GetMetricJSONHandler(w http.ResponseWriter, r *http.Request) {
	var m models.Metrics
	if err := service.JSONUnmarshal(r.Body, &m); err != nil {
		http.Error(w, "некорректный JSON", http.StatusBadRequest)
		return
	}

	if m.ID == "" {
		http.Error(w, "имя метрики не указано", http.StatusNotFound)
		return
	}

	var resp models.Metrics
	switch m.MType {
	case "gauge":
		v, ok := h.store.GetGaugeMetric(m.ID)
		if !ok {
			http.Error(w, "метрика не найдена", http.StatusNotFound)
			return
		}
		resp = models.Metrics{ID: m.ID, MType: "gauge", Value: &v}
	case "counter":
		v, ok := h.store.GetCounterMetric(m.ID)
		if !ok {
			http.Error(w, "метрика не найдена", http.StatusNotFound)
			return
		}
		resp = models.Metrics{ID: m.ID, MType: "counter", Delta: &v}
	default:
		http.Error(w, "недопустимый тип метрики "+m.MType, http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	service.JSONMarshal(w, resp)
}
