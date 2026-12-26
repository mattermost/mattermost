// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"errors"
	"fmt"
	"path"
	"runtime"
	"strconv"

	pkgerrors "github.com/pkg/errors"
)

const maxErrorOriginDepth = 32

// stringify formats alternating key/value pairs for logging. Errors are formatted with %v,
// so github.com/pkg/errors values log their message chain instead of a stack trace at every
// wrap, and an error in a value position is followed by a "<key>_origin" pair naming where
// it was created. Everything else keeps %+v so structs keep their field names.
func stringify(keyValuePairs []any) []string {
	keys := make(map[string]struct{}, len(keyValuePairs)/2)
	for i := 0; i+1 < len(keyValuePairs); i += 2 {
		keys[stringifyValue(keyValuePairs[i])] = struct{}{}
	}

	stringified := make([]string, 0, len(keyValuePairs))
	var key string
	for i, object := range keyValuePairs {
		value := stringifyValue(object)
		stringified = append(stringified, value)

		if i%2 == 0 {
			key = value
			continue
		}

		err, ok := object.(error)
		if !ok {
			continue
		}
		originKey := key + "_origin"
		if _, exists := keys[originKey]; exists {
			continue
		}
		if origin := errorOrigin(err); origin != "" {
			stringified = append(stringified, originKey, origin)
			keys[originKey] = struct{}{}
		}
	}
	return stringified
}

func stringifyValue(object any) string {
	if err, ok := object.(error); ok {
		// %v rather than err.Error(): fmt recovers the panic of a typed nil and prints <nil>.
		return fmt.Sprintf("%v", err)
	}
	return fmt.Sprintf("%+v", object)
}

// errorOrigin returns "<dir>/<file>:<line>" for the first frame of the innermost
// github.com/pkg/errors stack in err's Unwrap chain, or "" if there is none.
func errorOrigin(err error) (origin string) {
	// Unwrap on a typed nil, such as a nil *model.AppError, can panic.
	defer func() {
		if recover() != nil {
			origin = ""
		}
	}()

	var stack pkgerrors.StackTrace
	for depth := 0; err != nil; depth++ {
		if depth == maxErrorOriginDepth {
			return ""
		}
		if tracer, ok := err.(interface{ StackTrace() pkgerrors.StackTrace }); ok {
			stack = tracer.StackTrace()
		}
		err = errors.Unwrap(err)
	}
	if len(stack) == 0 {
		return ""
	}

	pc := uintptr(stack[0]) - 1
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return ""
	}
	file, line := fn.FileLine(pc)
	return path.Base(path.Dir(file)) + "/" + path.Base(file) + ":" + strconv.Itoa(line)
}

func toObjects(strings []string) []any {
	if strings == nil {
		return nil
	}
	objects := make([]any, len(strings))
	for i, string := range strings {
		objects[i] = string
	}
	return objects
}

func stringifyToObjects(keyValuePairs []any) []any {
	return toObjects(stringify(keyValuePairs))
}
