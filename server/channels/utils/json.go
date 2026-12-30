// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package utils

import (
	"errors"
	"io"
)

// MaxJSONValues bounds how many JSON values a request body may hold. Objects count twice.
// Webhooks, posts and dialogs of realistic size stay well under it.
const MaxJSONValues = 18000

// MaxJSONDepth bounds how deeply a request body may nest objects and arrays. Real payloads nest
// under 20 levels.
const MaxJSONDepth = 64

var ErrJSONTooComplex = errors.New("request body has too many or too deeply nested JSON values")

// CheckJSONValues returns ErrJSONTooComplex if data holds more than MaxJSONValues values or nests
// objects and arrays more than MaxJSONDepth levels deep. It does not validate the JSON: invalid
// input within the limits is left for the decoder to reject.
func CheckJSONValues(data []byte) error {
	count := 0
	depth := 0
	inString := false
	escaped := false
	for _, b := range data {
		if inString {
			switch {
			case escaped:
				escaped = false
			case b == '\\':
				escaped = true
			case b == '"':
				inString = false
			}
			continue
		}

		switch b {
		case '"':
			inString = true
		case '{':
			count += 2
			depth++
		case '[':
			count++
			depth++
		case ',':
			count++
		case '}', ']':
			depth = max(depth-1, 0)
		}
		if count > MaxJSONValues || depth > MaxJSONDepth {
			return ErrJSONTooComplex
		}
	}
	return nil
}

// ReadJSONBody reads all of r and checks it with CheckJSONValues, so the caller can reject the
// body before decoding it.
func ReadJSONBody(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if err := CheckJSONValues(data); err != nil {
		return nil, err
	}
	return data, nil
}
