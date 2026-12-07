package service

import (
	"strings"
	"testing"
)

type jsonTestItem struct {
	ID    string   `json:"id"`
	Value *float64 `json:"value,omitempty"`
}

func TestJsonUnmarshal_RoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{"объект", `{"id":"G","value":12.5}`},
		{"массив", `[{"id":"G","value":12.5}]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out jsonTestItem
			if tt.name == "массив" {
				var batch []jsonTestItem
				if err := JSONUnmarshal(strings.NewReader(tt.body), &batch); err != nil {
					t.Fatalf("JsonUnmarshal error: %v", err)
				}
				out = batch[0]
			} else {
				if err := JSONUnmarshal(strings.NewReader(tt.body), &out); err != nil {
					t.Fatalf("JsonUnmarshal error: %v", err)
				}
			}
			if out.ID != "G" || out.Value == nil || *out.Value != 12.5 {
				t.Errorf("неожиданный результат: %+v", out)
			}
		})
	}
}

func TestJsonUnmarshal_SendBytes(t *testing.T) {
	t.Parallel()

	var out jsonTestItem
	if err := JSONUnmarshal([]byte(`{"id":"B","value":7.0}`), &out); err != nil {
		t.Fatalf("JsonUnmarshal(bytes) error: %v", err)
	}
	if out.ID != "B" || out.Value == nil || *out.Value != 7.0 {
		t.Errorf("неожиданный результат: %+v", out)
	}

	if err := JSONUnmarshal(123, &out); err == nil {
		t.Errorf("ожидалась ошибка на неподдерживаемом источнике")
	}
}

func TestJsonUnmarshal_CheckInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
	}{
		{"битый JSON", "{bad"},
		{"текст вместо JSON", "not json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out jsonTestItem
			if err := JSONUnmarshal(strings.NewReader(tt.body), &out); err == nil {
				t.Errorf("ожидалась ошибка на входе %q", tt.body)
			}
		})
	}
}

func TestJsonMarshal(t *testing.T) {
	t.Parallel()

	var sb strings.Builder
	v := 1.5
	if err := JSONMarshal(&sb, jsonTestItem{ID: "W", Value: &v}); err != nil {
		t.Fatalf("JsonMarshal error: %v", err)
	}
	if !strings.Contains(sb.String(), `"id":"W"`) {
		t.Errorf("неожиданный вывод: %s", sb.String())
	}

	var out jsonTestItem
	if err := JSONUnmarshal(strings.NewReader(sb.String()), &out); err != nil {
		t.Errorf("round-trip через JsonMarshal не удался: %v", err)
	}
}
