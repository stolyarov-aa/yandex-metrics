package service

import (
	"fmt"
	"io"

	gjson "github.com/goccy/go-json"
)

func JSONUnmarshal(src any, v any) error {
	var data []byte

	switch s := src.(type) {
	case []byte:
		data = s
	case io.Reader:
		var err error
		data, err = io.ReadAll(s)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("JsonUnmarshal: неподдерживаемый источник данных %T", src)
	}

	return gjson.Unmarshal(data, v)
}

func JSONMarshal(w io.Writer, v any) error {
	return gjson.NewEncoder(w).Encode(v)
}
