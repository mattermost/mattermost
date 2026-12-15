// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package utils

import (
	"errors"
	"io"
)

// MaxJSONValues bounds how many JSON values a request body may hold, so that decoding it has
// bounded memory cost: the byte-size cap alone doesn't bound it, because a value can take as
// little as two bytes. Objects count twice, because a decoded map costs several times what any
// other value does. At this limit, the costliest shape measured (objects nested in one another,
// decoded into a free-form map) holds about 2.9 MiB once decoded. With the request body and the
// decoder's copy of it, a request padded to the default 300 KB byte cap holds about 3.6 to
// 3.9 MiB; most of those buffers are held without this check too. Webhooks, posts and dialogs of
// realistic size stay under the limit; synthetic extremes near the byte cap, such as 200 dialog
// elements of 50 options each, do not.
const MaxJSONValues = 18000

// MaxJSONDepth bounds how deeply a request body may nest objects and arrays. Decoding recurses
// once per level, so the decoding goroutine's stack grows with the nesting depth. Real payloads
// nest under 20 levels.
const MaxJSONDepth = 64

var ErrJSONTooComplex = errors.New("request body has too many or too deeply nested JSON values")

// CheckJSONValues returns ErrJSONTooComplex if data holds more than MaxJSONValues values or nests
// objects and arrays more than MaxJSONDepth levels deep. It counts each object outside strings as
// two, and each array and comma as one; that is never less than the number of values a decoder
// builds, minus one. It scans bytes without allocating and does not validate the JSON: invalid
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
			// Clamped so that stray closers in invalid input can't make room for deeper nesting.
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
