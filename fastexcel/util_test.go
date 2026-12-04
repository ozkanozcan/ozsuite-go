package fastexcel_test

import (
	"io"
	"os"
	"testing"
)

func readAll(path string) ([]byte, error) { return os.ReadFile(path) }

func mustOpen(t *testing.T, path string) io.Reader {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	return f
}
