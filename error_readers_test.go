package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// errorReadersAllowed are the functions that still pull a vendor's message
// out of an error body on their own. Everything else goes through
// internal/apierror.Extract, so the same body reads the same on every
// path. A reason says what the function does beside the message; an entry
// that no longer matches a function fails, so the list cannot rot.
var errorReadersAllowed = map[string]string{
	"internal/gateway/claude_signin.go refusedMessage":  "wording around the message: names the provider, says it refused owl's credential, and scrubs a key",
	"internal/gateway/codex_backend.go codexKeyRefused": "wording around the message: adds what to do about Codex's own sign-in",
	"internal/gateway/draw_dashscope.go dashScopeSaid":  "DashScope's {code,message} and its 'message (code)' wording; Extract has no top-level code for that shape",
	"internal/gateway/draw.go vendorMatchText":          "the text decisions have always matched: the whole body for a top-level message, a FastAPI detail string or Cloudflare's errors[]; display uses vendorMessage",
	"internal/gateway/image_mcp.go imageMCPSaid":        "the image MCP server's fallback: error.message, else the raw body cut at 500",
	"internal/imagemcp/imagemcp.go gatewaySaid":         "the image MCP client's fallback: error.message, else the trimmed raw body",
	"internal/provider/codex_usage_words.go codexSaid":  "prefers detail (a string or an object) over error, then the error's code; its order is Codex's own",
}

// TestErrorBodyReadersAreOne fails on a new hand-written reader of a
// vendor's error message: a function that takes a body ([]byte), returns
// one string, unmarshals JSON, and decodes a struct field tagged message,
// msg, detail or errors. Such a function reads a body its own way, and the
// same reply then says different things on different paths, which is what
// internal/apierror.Extract replaced. The functions listed in
// errorReadersAllowed do more than read the message, and their reasons are
// above.
func TestErrorBodyReadersAreOne(t *testing.T) {
	seen := map[string]bool{}
	var bad []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" ||
				d.Name() == "node_modules" || d.Name() == "third_party" || d.Name() == "site") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			bad = append(bad, path+": "+err.Error())
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !readsErrorBody(fn) {
				return true
			}
			key := strings.TrimPrefix(filepath.ToSlash(path), "./") + " " + fn.Name.Name
			seen[key] = true
			if _, ok := errorReadersAllowed[key]; !ok {
				bad = append(bad, key+" is a second error-body reader; use internal/apierror.Extract")
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for key := range errorReadersAllowed {
		if !seen[key] {
			bad = append(bad, "listed but absent: "+key)
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		t.Error(b)
	}
}

// readsErrorBody says a function has the shape of a hand-written message
// reader: a []byte parameter, exactly one string result, a json.Unmarshal
// call, and an anonymous struct whose message, msg, detail or errors field
// is a string, a *string, json.RawMessage or a slice. The four readers
// this batch replaced all had that shape.
func readsErrorBody(fn *ast.FuncDecl) bool {
	hasBody := false
	if fn.Type.Params != nil {
		for _, p := range fn.Type.Params.List {
			if isByteSlice(p.Type) {
				hasBody = true
			}
		}
	}
	if !hasBody || fn.Type.Results == nil {
		return false
	}
	rs := fn.Type.Results.List
	if len(rs) != 1 || len(rs[0].Names) > 1 || !isName(rs[0].Type, "string") {
		return false
	}
	unmarshals, hasField := false, false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Unmarshal" {
				unmarshals = true
			}
		case *ast.StructType:
			if hasMessageField(n) {
				hasField = true
			}
		}
		return true
	})
	return unmarshals && hasField
}

func isByteSlice(e ast.Expr) bool {
	a, ok := e.(*ast.ArrayType)
	return ok && isName(a.Elt, "byte")
}

func isName(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// hasMessageField says a struct has a field JSON-tagged message, msg,
// detail or errors whose type can hold text. A field tagged error alone is
// left out: it is as often a whole error object as a message, and the
// readers this guard is about read a message beside it.
func hasMessageField(st *ast.StructType) bool {
	if st.Fields == nil {
		return false
	}
	for _, f := range st.Fields.List {
		if f.Tag == nil {
			continue
		}
		tag := f.Tag.Value
		if !strings.Contains(tag, `json:"message"`) && !strings.Contains(tag, `json:"msg"`) &&
			!strings.Contains(tag, `json:"detail"`) && !strings.Contains(tag, `json:"errors"`) {
			continue
		}
		switch t := f.Type.(type) {
		case *ast.Ident:
			if t.Name == "string" || t.Name == "any" {
				return true
			}
		case *ast.StarExpr:
			if isName(t.X, "string") {
				return true
			}
		case *ast.SelectorExpr:
			if id, ok := t.X.(*ast.Ident); ok && id.Name == "json" && t.Sel.Name == "RawMessage" {
				return true
			}
		case *ast.ArrayType:
			return true
		}
	}
	return false
}
