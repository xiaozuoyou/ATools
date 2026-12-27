package calculatorfeature

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const limit = 200

type entry struct {
	Formula string    `json:"formula"`
	Value   float64   `json:"value"`
	Time    time.Time `json:"time"`
}

func load(path string) ([]entry, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []entry
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	return rows[:min(len(rows), limit)], nil
}

func save(path string, rows []entry) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".calculator-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := json.NewEncoder(file).Encode(rows[:min(limit, len(rows))]); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
