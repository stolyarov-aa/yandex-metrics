package service

import (
	"compress/gzip"
	"io"
)

func GzipWriter(w io.Writer) *gzip.Writer {
	return gzip.NewWriter(w)
}

func GzipReader(r io.Reader) (io.ReadCloser, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	return zr, nil
}
