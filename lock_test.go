package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// windowHelpers call Wails window methods (on Linux: InvokeSync on the GTK
// main thread) or take winMu/settingsMu.
var windowHelpers = map[string]bool{
	"hideWindow": true, "showInactive": true, "restoreInactive": true, "noFocus": true,
	"physicalBounds": true, "applyTitles": true, "currentFrame": true, "frame": true,
	"OpenSettings": true, "ShowPanel": true, "HidePanel": true, "capture": true,
	"checkPlacement": true, "RestoreInactive": true, "IsMinimised": true,
}

// TestNoWindowCallUnderMu enforces the locking rule documented on App: no
// Wails window method (nor a helper that calls one) between a mu.Lock()
// and its mu.Unlock(), or after mu.Lock() + defer mu.Unlock(). Code that
// may run on the main thread (OnShutdown) takes a.mu; a goroutine holding
// it while waiting for the main thread would deadlock.
func TestNoWindowCallUnderMu(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			for _, pos := range windowCallsUnderMu(fn.Body) {
				t.Errorf("%s: %s calls the window while holding mu", fset.Position(pos), fn.Name.Name)
			}
		}
	}
}

// isMuCall reports whether call is <x>.mu.<method>().
func isMuCall(call *ast.CallExpr, method string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != method {
		return false
	}
	switch x := sel.X.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name == "mu"
	case *ast.Ident:
		return x.Name == "mu"
	}
	return false
}

// touchesWindow reports whether call is a method on a .window or
// .settingsWin field, or one of windowHelpers.
func touchesWindow(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return windowHelpers[fun.Name]
	case *ast.SelectorExpr:
		if windowHelpers[fun.Sel.Name] {
			return true
		}
		for x := fun.X; x != nil; {
			s, ok := x.(*ast.SelectorExpr)
			if !ok {
				break
			}
			if s.Sel.Name == "window" || s.Sel.Name == "settingsWin" {
				return true
			}
			x = s.X
		}
	}
	return false
}

func windowCallsUnderMu(body *ast.BlockStmt) []token.Pos {
	type event struct {
		pos  token.Pos
		kind int // 0 lock, 1 unlock, 2 deferred unlock, 3 window call
	}
	var events []event
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false // runs later, on its own
		case *ast.DeferStmt:
			if isMuCall(n.Call, "Unlock") {
				events = append(events, event{n.Pos(), 2})
				return false
			}
		case *ast.CallExpr:
			switch {
			case isMuCall(n, "Lock"):
				events = append(events, event{n.Pos(), 0})
			case isMuCall(n, "Unlock"):
				events = append(events, event{n.Pos(), 1})
			case touchesWindow(n):
				events = append(events, event{n.Pos(), 3})
			}
		}
		return true
	})
	sort.Slice(events, func(i, j int) bool { return events[i].pos < events[j].pos })
	var bad []token.Pos
	locked, toEnd := false, false
	for _, e := range events {
		switch e.kind {
		case 0:
			locked = true
		case 1:
			if !toEnd {
				locked = false
			}
		case 2:
			toEnd = locked
		case 3:
			if locked {
				bad = append(bad, e.pos)
			}
		}
	}
	return bad
}
