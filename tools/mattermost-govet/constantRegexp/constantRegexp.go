// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package constantRegexp

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{
	Name: "constantRegexp",
	Doc:  "check for constant regexp patterns compiled inside function bodies, which should be package-level vars",
	Run:  run,
}

var regexpFuncs = map[string]bool{
	"MustCompile":      true,
	"Compile":          true,
	"MustCompilePOSIX": true,
	"CompilePOSIX":     true,
	"MatchString":      true,
	"Match":            true,
	"MatchReader":      true,
}

// oembedGeneratorPkgSuffix is a go:generate tool that runs once per invocation.
const oembedGeneratorPkgSuffix = "/channels/app/oembed/generator"

func run(pass *analysis.Pass) (any, error) {
	if strings.HasSuffix(pass.Pkg.Path(), oembedGeneratorPkgSuffix) {
		return nil, nil
	}

	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") || ast.IsGenerated(file) {
			continue
		}

		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name == "init" {
					continue
				}
				checkBody(pass, d.Body)
			case *ast.GenDecl:
				ast.Inspect(d, func(node ast.Node) bool {
					if lit, ok := node.(*ast.FuncLit); ok {
						checkBody(pass, lit.Body)
						return false
					}
					return true
				})
			}
		}
	}

	return nil, nil
}

func checkBody(pass *analysis.Pass, body *ast.BlockStmt) {
	if body == nil {
		return
	}

	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 || !isRegexpFunc(pass, call) {
			return true
		}

		if tv, ok := pass.TypesInfo.Types[call.Args[0]]; ok && tv.Value != nil {
			pass.Reportf(call.Pos(), "constant regexp pattern is compiled on every call; move it to a package-level var")
		}

		return true
	})
}

func isRegexpFunc(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn, ok := typeutil.Callee(pass.TypesInfo, call).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "regexp" {
		return false
	}

	return fn.Signature().Recv() == nil && regexpFuncs[fn.Name()]
}
