package service

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestGzipWriterGzipReader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{"короткое тело", "hello"},
		{"json-тело", `{"id":"test","value":42}`},
		{"пустое тело", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			gw := GzipWriter(&buf)
			if _, err := io.WriteString(gw, tt.body); err != nil {
				t.Fatalf("запись в gzip: %v", err)
			}
			if err := gw.Close(); err != nil {
				t.Fatalf("закрытие gzip: %v", err)
			}

			zr, err := GzipReader(&buf)
			if err != nil {
				t.Fatalf("gzip reader: %v", err)
			}
			defer zr.Close()

			got, err := io.ReadAll(zr)
			if err != nil {
				t.Fatalf("чтение: %v", err)
			}
			if string(got) != tt.body {
				t.Errorf("ожидалось '%s', получено '%s'", tt.body, got)
			}
		})
	}
}

func TestGzipReader_BadStream(t *testing.T) {
	t.Parallel()

	_, err := GzipReader(strings.NewReader("не gzip"))
	if err == nil {
		t.Errorf("ожидалась ошибка на битом gzip-потоке")
	}
}
