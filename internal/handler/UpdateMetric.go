package handler

import (
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	errs "github.com/stolyarov-aa/yandex-metrics/internal/errors"
	"github.com/stolyarov-aa/yandex-metrics/internal/service"

	model "github.com/stolyarov-aa/yandex-metrics/internal/model"
)

func updateMetric(h *HandlerHub, metricType string, metricName string, metricValue string) error {
	if metricType != "gauge" && metricType != "counter" {
		return &errs.InvalidMetricTypeError{MetricType: metricType}
	} else if metricName == "" {
		return &errs.InvalidMetricNameError{MetricName: "<<Имя не указано>>"}
	}

	switch metricType {
	case "gauge":
		n, err := strconv.ParseFloat(metricValue, 64)
		if err != nil {
			return &errs.InvalidMetricDataTypeError{MetricType: metricType, MetricName: metricName, DataType: metricValue}
		}
		h.store.SetGaugeMetric(metricName, n)
	case "counter":
		n, err := strconv.ParseInt(metricValue, 10, 64)
		if err != nil {
			return &errs.InvalidMetricDataTypeError{MetricType: metricType, MetricName: metricName, DataType: metricValue}
		}
		h.store.AddCounterMetric(metricName, n)
	}

	return nil
}

func (h *HandlerHub) UpdateMetricHandler(w http.ResponseWriter, r *http.Request) {
	metricType := chi.URLParam(r, "type")
	metricName := chi.URLParam(r, "name")
	metricValue := chi.URLParam(r, "value")

	if err := updateMetric(h, metricType, metricName, metricValue); err != nil {
		switch err.(type) {
		case *errs.InvalidMetricTypeError:
			http.Error(w, err.Error(), http.StatusBadRequest)
		case *errs.InvalidMetricNameError:
			http.Error(w, err.Error(), http.StatusNotFound)
		case *errs.InvalidMetricDataTypeError:
			http.Error(w, err.Error(), http.StatusBadRequest)
		default:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *HandlerHub) UpdateMetricJSONHandler(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "не удалось прочитать тело запроса", http.StatusBadRequest)
		return
	}

	metrics := []model.Metrics{}
	if len(raw) > 0 && raw[0] == '[' {
		if err := service.JsonUnmarshal(raw, &metrics); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}
	} else {
		var m model.Metrics
		if err := service.JsonUnmarshal(raw, &m); err != nil {
			http.Error(w, "некорректный JSON", http.StatusBadRequest)
			return
		}
		metrics = append(metrics, m)
	}

	for _, m := range metrics {
		if m.ID == "" {
			http.Error(w, "имя метрики не указано", http.StatusNotFound)
			return
		}
		switch m.MType {
		case "gauge":
			if m.Value == nil {
				http.Error(w, "value не задано для gauge", http.StatusBadRequest)
				return
			}
			h.store.SetGaugeMetric(m.ID, *m.Value)
		case "counter":
			if m.Delta == nil {
				http.Error(w, "delta не задана для counter", http.StatusBadRequest)
				return
			}
			h.store.AddCounterMetric(m.ID, *m.Delta)
		default:
			http.Error(w, "недопустимый тип метрики "+m.MType, http.StatusBadRequest)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
}
