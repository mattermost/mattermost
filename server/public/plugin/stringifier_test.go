// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package plugin

import (
	"fmt"
	"path"
	"runtime"
	"strconv"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func currentOrigin() string {
	_, file, line, _ := runtime.Caller(1)
	return path.Base(path.Dir(file)) + "/" + path.Base(file) + ":" + strconv.Itoa(line)
}

// newRootError returns a github.com/pkg/errors error and the location it was created at.
func newRootError() (origin string, err error) {
	err, origin = errors.New("root"), currentOrigin()
	return origin, err
}

func mustRootError() error {
	_, err := newRootError()
	return err
}

func TestStringify(t *testing.T) {
	t.Run("NilShouldReturnEmpty", func(t *testing.T) {
		strings := stringify(nil)
		assert.Empty(t, strings)
	})
	t.Run("EmptyShouldReturnEmpty", func(t *testing.T) {
		strings := stringify(make([]any, 0))
		assert.Empty(t, strings)
	})
	t.Run("PrimitivesAndCompositesShouldReturnCorrectValues", func(t *testing.T) {
		type S struct {
			Name string
			N    int
		}
		strings := stringify([]any{
			"int", 1234,
			"float", 3.14159265358979323846264338327950288419716939937510,
			"bool", true,
			"string", "foo",
			"nil", nil,
			"slice", []string{"foo", "bar"},
			"map", map[string]int{"one": 1, "two": 2},
			"stringer", &WithString{},
			"pointer", &WithoutString{},
			"struct", S{Name: "a", N: 1},
		})
		assert.Equal(t, []string{
			"int", "1234",
			"float", "3.141592653589793",
			"bool", "true",
			"string", "foo",
			"nil", "<nil>",
			"slice", "[foo bar]",
			"map", "map[one:1 two:2]",
			"stringer", "string",
			"pointer", "&{}",
			"struct", "{Name:a N:1}",
		}, strings)
	})

	t.Run("WrappedPkgErrorShouldReturnMessageAndOrigin", func(t *testing.T) {
		origin, root := newRootError()
		err := errors.Wrap(errors.Wrap(root, "mid"), "top")

		strings := stringify([]any{"err", err})

		assert.Equal(t, []string{"err", "top: mid: root", "err_origin", origin}, strings)
	})

	t.Run("OriginShouldBeFirstWrapOfNonPkgError", func(t *testing.T) {
		err, origin := errors.Wrap(fmt.Errorf("plain root"), "wrapped"), currentOrigin()

		strings := stringify([]any{"error", err})

		assert.Equal(t, []string{"error", "wrapped: plain root", "error_origin", origin}, strings)
	})

	t.Run("OriginShouldBeFoundUnderStdlibWrap", func(t *testing.T) {
		origin, root := newRootError()
		err := fmt.Errorf("outer: %w", errors.WithMessage(root, "mid"))

		strings := stringify([]any{"err", err})

		assert.Equal(t, []string{"err", "outer: mid: root", "err_origin", origin}, strings)
	})

	t.Run("ErrorWithoutStackShouldReturnMessageOnly", func(t *testing.T) {
		strings := stringify([]any{"err", fmt.Errorf("outer: %w", fmt.Errorf("root"))})

		assert.Equal(t, []string{"err", "outer: root"}, strings)
	})

	t.Run("ErrorImplementingStringerShouldUseErrorMessage", func(t *testing.T) {
		strings := stringify([]any{"err", &WithStringAndError{}})

		assert.Equal(t, []string{"err", "error"}, strings)
	})

	t.Run("TypedNilErrorShouldNotPanic", func(t *testing.T) {
		var appErr *model.AppError
		var nilErr error = appErr

		var strings []string
		require.NotPanics(t, func() {
			strings = stringify([]any{
				"err", nilErr,
				"wrapped", fmt.Errorf("outer: %w", nilErr),
				"pkg_wrapped", errors.Wrap(nilErr, "outer"),
			})
		})
		require.Len(t, strings, 6, "no origin should be added")
		assert.Equal(t, []string{"err", "<nil>", "wrapped", "outer: <nil>", "pkg_wrapped"}, strings[:5])
	})

	t.Run("ExistingOriginKeyShouldNotBeDuplicated", func(t *testing.T) {
		strings := stringify([]any{"err", mustRootError(), "err_origin", "custom"})

		assert.Equal(t, []string{"err", "root", "err_origin", "custom"}, strings)
	})

	t.Run("OddLengthErrorShouldReturnMessageWithoutOrigin", func(t *testing.T) {
		strings := stringify([]any{errors.Wrap(mustRootError(), "top")})

		assert.Equal(t, []string{"top: root"}, strings)
	})

	t.Run("ErrorInKeyPositionShouldReturnMessageWithoutOrigin", func(t *testing.T) {
		strings := stringify([]any{"a", "b", errors.Wrap(mustRootError(), "top")})

		assert.Equal(t, []string{"a", "b", "top: root"}, strings)
	})

	t.Run("OriginShouldFollowEachErrorValue", func(t *testing.T) {
		firstOrigin, first := newRootError()
		secondOrigin, second := newRootError()

		strings := stringify([]any{"first", first, "n", 1, "second", second})

		assert.Equal(t, []string{
			"first", "root", "first_origin", firstOrigin,
			"n", "1",
			"second", "root", "second_origin", secondOrigin,
		}, strings)
	})

	t.Run("StringHoldingStackShouldBeUnchanged", func(t *testing.T) {
		stack := fmt.Sprintf("%+v", mustRootError())

		strings := stringify([]any{"stack", stack})

		assert.Equal(t, []string{"stack", stack}, strings)
		assert.Contains(t, strings[1], "stringifier_test.go")
	})

	t.Run("CyclicUnwrapShouldReturnNoOrigin", func(t *testing.T) {
		loop := &cyclicError{}
		loop.next = loop

		strings := stringify([]any{"err", loop})

		assert.Equal(t, []string{"err", "cyclic"}, strings)
	})
}

type cyclicError struct {
	next error
}

func (e *cyclicError) Error() string { return "cyclic" }
func (e *cyclicError) Unwrap() error { return e.next }

type WithString struct {
}

func (*WithString) String() string {
	return "string"
}

type WithoutString struct {
}

type WithStringAndError struct {
}

func (*WithStringAndError) String() string {
	return "string"
}

func (*WithStringAndError) Error() string {
	return "error"
}

func TestToObjects(t *testing.T) {
	t.Run("NilShouldReturnNil", func(t *testing.T) {
		objects := toObjects(nil)
		assert.Nil(t, objects)
	})
	t.Run("EmptyShouldReturnEmpty", func(t *testing.T) {
		objects := toObjects(make([]string, 0))
		assert.Empty(t, objects)
	})
	t.Run("ShouldReturnSliceOfObjects", func(t *testing.T) {
		objects := toObjects([]string{"foo", "bar"})
		assert.Equal(t, []any{"foo", "bar"}, objects)
	})
}
