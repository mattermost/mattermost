package a

import (
	"regexp"
	"testing"
)

func TestSomething(t *testing.T) {
	_ = regexp.MustCompile(`^test$`)
}
