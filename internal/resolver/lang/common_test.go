package lang

import (
	"testing"

	"github.com/roshankumar0036singh/gographctx/internal/graph"
	"github.com/roshankumar0036singh/gographctx/internal/parser"
	"github.com/roshankumar0036singh/gographctx/internal/resolver"
)

// buildRCWithFile constructs a ResolutionContext with a single indexed Go file,
// which is all InferUnannotatedReturnType needs (it reads rc.Files, not the View).
func buildRCWithFile(pf *parser.ParsedFile) *resolver.ResolutionContext {
	rc := &resolver.ResolutionContext{}
	rc.IndexFiles([]*parser.ParsedFile{pf})
	return rc
}

func goFuncNode(qname, file string) graph.Node {
	last := qname
	for i := len(qname) - 1; i >= 0; i-- {
		if qname[i] == ':' {
			last = qname[i+1:]
			break
		}
	}
	return graph.Node{Kind: graph.KindFunction, Name: last, QName: qname, File: file}
}

// TestInferUnannotatedReturnType_SelfReturn verifies the `return self` path infers
// the receiver type (a very common unannotated Go/Java/Python pattern).
func TestInferUnannotatedReturnType_SelfReturn(t *testing.T) {
	pf := &parser.ParsedFile{
		Path:     "repo/svc/user.go",
		Language: "go",
		Functions: []parser.ParsedFunction{
			{
				Name:         "GetUser",
				QName:        "repo/svc::Repo::GetUser",
				ReceiverType: "svc.Repo",
				ReturnType:   "", // unannotated
				ReturnExprs:  []parser.ParsedLocalVar{{InitAlias: "self"}},
			},
		},
	}
	rc := buildRCWithFile(pf)
	fn := goFuncNode("repo/svc::Repo::GetUser", pf.Path)
	if got := InferUnannotatedReturnType(rc, fn, 0); got != "svc.Repo" {
		t.Fatalf("InferUnannotatedReturnType(self) = %q, want %q", got, "svc.Repo")
	}
}

// TestInferUnannotatedReturnType_ParamTiedReturn verifies `return param` infers the
// parameter's declared type.
func TestInferUnannotatedReturnType_ParamTiedReturn(t *testing.T) {
	pf := &parser.ParsedFile{
		Path:     "repo/svc/user.go",
		Language: "go",
		Functions: []parser.ParsedFunction{
			{
				Name:        "Wrap",
				QName:       "repo/svc::Wrap",
				ReturnType:  "",
				Params:      []graph.Param{{Name: "in", Type: "*User"}},
				ReturnExprs: []parser.ParsedLocalVar{{InitAlias: "in"}},
			},
		},
	}
	rc := buildRCWithFile(pf)
	fn := goFuncNode("repo/svc::Wrap", pf.Path)
	if got := InferUnannotatedReturnType(rc, fn, 0); got != "User" {
		t.Fatalf("InferUnannotatedReturnType(param) = %q, want %q (pointer stripped)", got, "User")
	}
}

// TestInferUnannotatedReturnType_ExplicitReturnTypePresent verifies an annotated
// return type is returned as-is (no inference needed).
func TestInferUnannotatedReturnType_ExplicitReturnTypePresent(t *testing.T) {
	pf := &parser.ParsedFile{
		Path:     "repo/svc/user.go",
		Language: "go",
		Functions: []parser.ParsedFunction{
			{
				Name:        "GetUser",
				QName:       "repo/svc::GetUser",
				ReturnType:  "*User",
				ReturnExprs: []parser.ParsedLocalVar{{InitAlias: "self"}},
			},
		},
	}
	rc := buildRCWithFile(pf)
	fn := goFuncNode("repo/svc::GetUser", pf.Path)
	if got := InferUnannotatedReturnType(rc, fn, 0); got != "*User" {
		t.Fatalf("InferUnannotatedReturnType(explicit) = %q, want %q", got, "*User")
	}
}

// TestInferUnannotatedReturnType_NotUnanimous verifies conflicting return expressions
// yield "" (ambiguous, do not guess).
func TestInferUnannotatedReturnType_NotUnanimous(t *testing.T) {
	pf := &parser.ParsedFile{
		Path:     "repo/svc/user.go",
		Language: "go",
		Functions: []parser.ParsedFunction{
			{
				Name:         "Choose",
				QName:        "repo/svc::Choose",
				ReceiverType: "svc.Repo",
				ReturnType:   "",
				Params:       []graph.Param{{Name: "in", Type: "User"}},
				ReturnExprs: []parser.ParsedLocalVar{
					{InitAlias: "self"}, // -> svc.Repo
					{InitAlias: "in"},   // -> User (param)
				},
			},
		},
	}
	rc := buildRCWithFile(pf)
	fn := goFuncNode("repo/svc::Choose", pf.Path)
	if got := InferUnannotatedReturnType(rc, fn, 0); got != "" {
		t.Fatalf("InferUnannotatedReturnType(conflicting) = %q, want empty", got)
	}
}

// TestInferUnannotatedReturnType_EarlyReturns covers all cheap-failure paths.
func TestInferUnannotatedReturnType_EarlyReturns(t *testing.T) {
	pf := &parser.ParsedFile{
		Path:     "a.go",
		Language: "go",
		Functions: []parser.ParsedFunction{
			{Name: "NoReturns", QName: "a::NoReturns"}, // no ReturnExprs
			{Name: "Annotated", QName: "a::Annotated", ReturnType: "int"},
		},
	}
	rc := buildRCWithFile(pf)

	cases := []struct {
		name  string
		rc    *resolver.ResolutionContext
		fn    graph.Node
		depth int
		want  string
	}{
		{"nil rc", nil, goFuncNode("a::Annotated", "a.go"), 0, ""},
		{"depth exceeded", rc, goFuncNode("a::Annotated", "a.go"), 3, ""},
		{"empty file", rc, graph.Node{Kind: graph.KindFunction, QName: "a::Annotated", File: ""}, 0, ""},
		{"empty qname", rc, graph.Node{Kind: graph.KindFunction, File: "a.go"}, 0, ""},
		{"file not indexed", rc, goFuncNode("a::Missing", "nope.go"), 0, ""},
		{"function not found", rc, goFuncNode("a::Nope", "a.go"), 0, ""},
		{"no return exprs", rc, goFuncNode("a::NoReturns", "a.go"), 0, ""},
		{"annotated passthrough", rc, goFuncNode("a::Annotated", "a.go"), 0, "int"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InferUnannotatedReturnType(tc.rc, tc.fn, tc.depth); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// buildTestView constructs a ReadView over a graph containing the given nodes.
func buildTestView(t *testing.T, nodes ...graph.Node) *graph.ReadView {
	t.Helper()
	g := &graph.Graph{}
	for _, n := range nodes {
		if _, err := g.AddNode(n); err != nil {
			t.Fatalf("AddNode(%q) failed: %v", n.QName, err)
		}
	}
	var view *graph.ReadView
	g.View(func(v *graph.ReadView) { view = v })
	if view == nil {
		t.Fatal("failed to build ReadView")
	}
	return view
}

// TestLookupChainedMethodReturnType_ViaQName builds a graph with a method that has an
// explicit return type and verifies the chained lookup resolves it through the View.
func TestLookupChainedMethodReturnType_ViaQName(t *testing.T) {
	view := buildTestView(t, graph.Node{
		Kind:       graph.KindFunction,
		Name:       "GetUser",
		QName:      "svc.Repo::GetUser",
		File:       "repo/svc/user.go",
		ReturnType: "*User",
	})
	rc := &resolver.ResolutionContext{View: view}
	cur := resolver.TypeInfo{Name: "Repo", QName: "svc.Repo", Package: "svc"}
	ti, ok := lookupChainedMethodReturnType(rc, cur, "GetUser")
	if !ok {
		t.Fatal("expected lookup to succeed")
	}
	if ti.Name != "User" {
		t.Fatalf("resolved name = %q, want %q (pointer stripped)", ti.Name, "User")
	}
	if ti.Package != "svc.Repo" {
		t.Fatalf("resolved package/scope = %q, want %q", ti.Package, "svc.Repo")
	}
}

// TestLookupChainedMethodReturnType_NotFound verifies a method with no concrete return
// is reported as not found (no silent guess).
func TestLookupChainedMethodReturnType_NotFound(t *testing.T) {
	view := buildTestView(t, graph.Node{
		Kind:  graph.KindFunction,
		Name:  "DoesNotExist",
		QName: "svc.Repo::DoesNotExist",
		File:  "repo/svc/user.go",
	})
	rc := &resolver.ResolutionContext{View: view}
	cur := resolver.TypeInfo{Name: "Repo", QName: "svc.Repo", Package: "svc"}
	if _, ok := lookupChainedMethodReturnType(rc, cur, "DoesNotExist"); ok {
		t.Fatal("expected not-found for method with empty return and no inference")
	}
}

// TestLookupChainedMethodReturnType_EarlyReturns covers cheap failures: nil context
// and empty method name.
func TestLookupChainedMethodReturnType_EarlyReturns(t *testing.T) {
	rc := &resolver.ResolutionContext{}
	if _, ok := lookupChainedMethodReturnType(rc, resolver.TypeInfo{Name: "Foo", QName: "p::Foo"}, ""); ok {
		t.Fatal("empty method name should not resolve")
	}
	if _, ok := lookupChainedMethodReturnType(nil, resolver.TypeInfo{Name: "Foo", QName: "p::Foo"}, "Bar"); ok {
		t.Fatal("nil rc should not resolve")
	}
}
