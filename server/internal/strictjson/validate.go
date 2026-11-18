// Package strictjson rejects ambiguous JSON before decoding client intent.
package strictjson

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// Validate requires one object, unique lowercase keys, non-null values, valid
// UTF-8, and at most sixteen nested containers. Limits on bytes belong to transport.
func Validate(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return errors.New("JSON object required")
	}
	if err := container(d, '{', 1); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON")
	}
	return nil
}

func container(d *json.Decoder, kind json.Delim, depth int) error {
	if depth > 16 {
		return errors.New("JSON nesting limit")
	}
	seen := make(map[string]bool)
	for d.More() {
		if kind == '{' {
			token, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := token.(string)
			if !ok || seen[key] || key != strings.ToLower(key) {
				return errors.New("duplicate or noncanonical field")
			}
			seen[key] = true
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		if token == nil {
			return errors.New("null field")
		}
		if delimiter, ok := token.(json.Delim); ok {
			if delimiter != '{' && delimiter != '[' {
				return errors.New("unexpected delimiter")
			}
			if err := container(d, delimiter, depth+1); err != nil {
				return err
			}
		}
	}
	end, err := d.Token()
	if err != nil || kind == '{' && end != json.Delim('}') || kind == '[' && end != json.Delim(']') {
		return errors.New("unterminated JSON")
	}
	return nil
}
