// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contextErrReturn

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/mattermost/mattermost/tools/mattermost-govet/util"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

var Analyzer = &analysis.Analyzer{
	Name:     "contextErrReturn",
	Doc:      "check that API handlers and helpers taking a *web.Context return after setting c.Err.",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

// errSetters are the web.Context methods that assign c.Err.
var errSetters = map[string]bool{
	"SetError":                          true,
	"SetInvalidParam":                   true,
	"SetInvalidParamWithDetails":        true,
	"SetInvalidParamWithErr":            true,
	"SetInvalidURLParam":                true,
	"SetServerBusyError":                true,
	"SetInvalidRemoteIdError":           true,
	"SetInvalidRemoteClusterTokenError": true,
	"SetJSONEncodingError":              true,
	"SetCommandNotFoundError":           true,
	"SetPermissionError":                true,
}

// allowList holds framework functions that rewrite an existing c.Err rather
// than set a new one, keyed by types.Func.FullName.
var allowList = map[string]bool{
	"(" + util.WebPkgPath + ".Handler).handleContextError": true,
}

func run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	inspect.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		funDecl := n.(*ast.FuncDecl)
		if funDecl.Body == nil || !isInScope(pass, funDecl) {
			return
		}
		checkList(pass, funDecl.Body.List, false)
	})
	return nil, nil
}

// isInScope reports whether funDecl takes a *web.Context parameter. This
// covers every function facts.IsApiHandler marks, plus helpers and the
// handlers in channels/web. Context methods are excluded because the context
// is their receiver, not a parameter.
func isInScope(pass *analysis.Pass, funDecl *ast.FuncDecl) bool {
	if obj, ok := pass.TypesInfo.Defs[funDecl.Name].(*types.Func); ok && allowList[obj.FullName()] {
		return false
	}
	for _, field := range funDecl.Type.Params.List {
		if isContext(pass, field.Type) {
			return true
		}
	}
	return false
}

// isContext reports whether expr is a *web.Context, including through the
// api4.Context alias.
func isContext(pass *analysis.Pass, expr ast.Expr) bool {
	ptr, ok := pass.TypesInfo.TypeOf(expr).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == util.WebPkgPath && obj.Name() == "Context"
}

// checkList reports a statement list that ends with an error setter while
// control can still reach more statements of the function. continues tells
// whether control reaches more statements once the list completes.
func checkList(pass *analysis.Pass, stmts []ast.Stmt, continues bool) {
	for i, stmt := range stmts {
		nestedContinues := continues
		if i+1 < len(stmts) {
			nestedContinues = !isInertReturn(stmts[i+1]) && !isErrGuard(pass, stmts[i+1])
		}
		checkStmt(pass, stmt, nestedContinues)
	}

	if continues && len(stmts) > 0 && isErrSetter(pass, stmts[len(stmts)-1]) {
		pass.Reportf(stmts[len(stmts)-1].Pos(), "c.Err is set but the handler keeps running; add a return")
	}
}

func checkStmt(pass *analysis.Pass, stmt ast.Stmt, continues bool) {
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		checkList(pass, s.List, continues)
	case *ast.IfStmt:
		checkList(pass, s.Body.List, continues)
		if s.Else != nil {
			checkStmt(pass, s.Else, continues)
		}
	case *ast.SwitchStmt:
		checkClauses(pass, s.Body, continues)
	case *ast.TypeSwitchStmt:
		checkClauses(pass, s.Body, continues)
	case *ast.SelectStmt:
		checkClauses(pass, s.Body, continues)
	case *ast.ForStmt:
		checkList(pass, s.Body.List, true)
	case *ast.RangeStmt:
		checkList(pass, s.Body.List, true)
	case *ast.LabeledStmt:
		checkStmt(pass, s.Stmt, continues)
	}
}

func checkClauses(pass *analysis.Pass, body *ast.BlockStmt, continues bool) {
	for _, clause := range body.List {
		switch c := clause.(type) {
		case *ast.CaseClause:
			checkList(pass, c.Body, continues)
		case *ast.CommClause:
			checkList(pass, c.Body, continues)
		}
	}
}

// isInertReturn reports whether stmt is a return that runs no further code.
func isInertReturn(stmt ast.Stmt) bool {
	ret, ok := stmt.(*ast.ReturnStmt)
	if !ok {
		return false
	}
	inert := true
	for _, result := range ret.Results {
		ast.Inspect(result, func(n ast.Node) bool {
			switch n.(type) {
			case *ast.CallExpr, *ast.FuncLit:
				inert = false
			}
			return inert
		})
	}
	return inert
}

// isErrGuard reports whether stmt is `if c.Err != nil { return }`.
func isErrGuard(pass *analysis.Pass, stmt ast.Stmt) bool {
	ifStmt, ok := stmt.(*ast.IfStmt)
	if !ok || ifStmt.Init != nil || len(ifStmt.Body.List) == 0 || !isInertReturn(ifStmt.Body.List[0]) {
		return false
	}
	cond, ok := ifStmt.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.NEQ {
		return false
	}
	nilIdent, ok := cond.Y.(*ast.Ident)
	if !ok || nilIdent.Name != "nil" {
		return false
	}
	sel, ok := cond.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Err" && isContext(pass, sel.X)
}

func isErrSetter(pass *analysis.Pass, stmt ast.Stmt) bool {
	switch s := stmt.(type) {
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		return ok && errSetters[sel.Sel.Name] && isContext(pass, sel.X)
	case *ast.AssignStmt:
		for i, lhs := range s.Lhs {
			sel, ok := lhs.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Err" || !isContext(pass, sel.X) {
				continue
			}
			// c.Err = nil clears the error rather than setting one.
			if len(s.Rhs) == len(s.Lhs) && pass.TypesInfo.Types[s.Rhs[i]].IsNil() {
				continue
			}
			return true
		}
	}
	return false
}
