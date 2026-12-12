package common

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// AppearanceColor holds a single color or a light/dark pair without depending on UI theme types.
type AppearanceColor[T ~string] struct {
	Value, Light, Dark T
}

func (c AppearanceColor[T]) ForAppearance(dark bool) T {
	if c.Light == "" && c.Dark == "" {
		return c.Value
	}
	if dark {
		return c.Dark
	}
	return c.Light
}

// MarshalJSON preserves the scalar form used by existing plugin payloads.
func (c AppearanceColor[T]) MarshalJSON() ([]byte, error) {
	if c.Light == "" && c.Dark == "" {
		return json.Marshal(c.Value)
	}
	if c.Value != "" || c.Light == "" || c.Dark == "" {
		return nil, errors.New("color requires either one value or a complete light/dark pair")
	}
	return json.Marshal(struct {
		Light T `json:"light"`
		Dark  T `json:"dark"`
	}{c.Light, c.Dark})
}

// UnmarshalJSON rejects partial or nested pairs so switching themes always yields a scalar.
func (c *AppearanceColor[T]) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) || len(data) > 0 && data[0] == '"' {
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*c = AppearanceColor[T]{Value: value}
		return nil
	}
	var pair struct {
		Light T `json:"light"`
		Dark  T `json:"dark"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&pair); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF || pair.Light == "" || pair.Dark == "" {
		return errors.New("color requires nonempty light and dark values")
	}
	*c = AppearanceColor[T]{Light: pair.Light, Dark: pair.Dark}
	return nil
}
