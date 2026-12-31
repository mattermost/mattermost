package a

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const namedPattern = `^[a-z]+$`

var packageLevel = regexp.MustCompile(`^[0-9]+$`)

var packageLevelFuncLit = func(s string) bool {
	return regexp.MustCompile(`x`).MatchString(s) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
}

func init() {
	_ = regexp.MustCompile(`^init$`)
}

func literal() {
	_ = regexp.MustCompile(`^literal$`) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
}

func namedConstant() {
	_, _ = regexp.Compile(namedPattern) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
}

func constantConcatenation() {
	_ = regexp.MustCompilePOSIX("^" + namedPattern) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
}

func allFuncs(s string, b []byte) {
	_, _ = regexp.CompilePOSIX(`a`)                      // want `constant regexp pattern is compiled on every call; move it to a package-level var`
	_, _ = regexp.MatchString(`a`, s)                    // want `constant regexp pattern is compiled on every call; move it to a package-level var`
	_, _ = regexp.Match(`a`, b)                          // want `constant regexp pattern is compiled on every call; move it to a package-level var`
	_, _ = regexp.MatchReader(`a`, strings.NewReader(s)) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
	_ = regexp.MustCompile(regexp.QuoteMeta(s))
	_ = regexp.QuoteMeta(`a.b`)
	_, _ = filepath.Match(`*.go`, s)
}

func nestedFuncLit() func() {
	return func() {
		_ = regexp.MustCompile(`nested`) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
	}
}

func nonConstant(userPattern string) {
	_ = regexp.MustCompile(userPattern)
	_ = regexp.MustCompile("^" + userPattern + "$")
	_ = regexp.MustCompile(fmt.Sprintf("^%s$", namedPattern))
}

func regexpMethods() bool {
	return packageLevel.MatchString("") || packageLevel.Match([]byte("x"))
}

type task struct{}

func (task) init() {
	_ = regexp.MustCompile(`^method$`) // want `constant regexp pattern is compiled on every call; move it to a package-level var`
}
