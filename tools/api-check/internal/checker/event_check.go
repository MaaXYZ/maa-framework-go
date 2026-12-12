package checker

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// eventDetailIDTypes maps event detail JSON keys to the native id typedef that
// produces them. Each typedef is resolved through the headers, so the check
// compares the Go field against the actual native width instead of assuming
// int64. Add a key here when a detail payload gains an id field; an unmapped
// integer field with an ID-shaped name is reported rather than skipped.
var eventDetailIDTypes = map[string]string{
	"res_id":         "MaaResId",
	"ctrl_id":        "MaaCtrlId",
	"id":             "MaaId",
	"context_id":     "MaaId",
	"list_id":        "MaaId",
	"task_id":        "MaaTaskId",
	"parent_task_id": "MaaTaskId",
	"node_id":        "MaaNodeId",
	"from_node_id":   "MaaNodeId",
	"to_node_id":     "MaaNodeId",
	"reco_id":        "MaaRecoId",
	"action_id":      "MaaActId",
	"wf_id":          "MaaWfId",
	// reco_ids is the only ID list in the detail payloads.
	"reco_ids": "MaaRecoId",
}

// checkEventDetailIDTypes verifies that every ID field on an event detail
// struct decodes with the Go type matching its native typedef. Native ids are
// MaaId, an int64_t alias, so a uint64 field cannot round-trip the value that
// the tasker query APIs accept.
func checkEventDetailIDTypes(repoRoot, headerDir string) ([]issue, error) {
	aliases, err := parseCTypedefAliases(headerDir)
	if err != nil {
		return nil, err
	}
	want := make(map[string]string, len(eventDetailIDTypes))
	for key, typedef := range eventDetailIDTypes {
		got := normalizeCTypeCanonical(typedef, aliases)
		if strings.HasPrefix(got, "named:") || strings.HasPrefix(got, "<unsupported") {
			want[key] = ""
			continue
		}
		want[key] = got
	}

	source := filepath.Join(repoRoot, "event.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, source, nil, 0)
	if err != nil {
		return nil, err
	}
	typeDefs := collectGoTypeDefs(f)

	var issues []issue
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			spec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			// Only exported detail types are decoded from native payloads.
			if !spec.Name.IsExported() {
				continue
			}
			structType, ok := spec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, field := range structType.Fields.List {
				// Embedded fields are checked where they are declared.
				for _, fieldName := range field.Names {
					if !fieldName.IsExported() {
						continue
					}
					got, isSlice, isInteger := goEventIDFieldType(field.Type, typeDefs)
					key := pipelineFieldJSONName(field)
					typedef, mapped := eventDetailIDTypes[key]
					if !mapped {
						// Only an unmapped integer field with an id-shaped name
						// is a likely missing mapping; other fields, such as a
						// UUID string, are not ids.
						name := fieldName.Name
						if isInteger && (name == "ID" || strings.HasSuffix(name, "ID") || strings.HasSuffix(name, "IDs")) {
							issues = append(issues, issue{section: sectionEvents, message: fmt.Sprintf(
								"event detail ID field %s.%s has unrecognized JSON key %q",
								spec.Name.Name, name, key)})
						}
						continue
					}
					if want[key] == "" {
						issues = append(issues, issue{section: sectionEvents, message: fmt.Sprintf(
							"event detail ID field %s.%s cannot resolve native %s",
							spec.Name.Name, fieldName.Name, typedef)})
						continue
					}
					name := fieldName.Name
					wantKey := want[key]
					if key == "reco_ids" {
						if !isSlice {
							issues = append(issues, issue{section: sectionEvents, message: fmt.Sprintf(
								"event detail ID field %s.%s decodes %s as a scalar, want []%s",
								spec.Name.Name, name, key, wantKey)})
							continue
						}
					} else if isSlice {
						issues = append(issues, issue{section: sectionEvents, message: fmt.Sprintf(
							"event detail ID field %s.%s decodes %s as a slice, want a scalar %s",
							spec.Name.Name, name, key, wantKey)})
						continue
					}
					if got != wantKey {
						pos := fset.Position(fieldName.Pos())
						rel, err := filepath.Rel(repoRoot, pos.Filename)
						if err != nil {
							rel = pos.Filename
						}
						issues = append(issues, issue{section: sectionEvents, message: fmt.Sprintf(
							"event detail ID type mismatch: %s.%s at %s:%d go=%s native=%s(%s)",
							spec.Name.Name, name, filepath.ToSlash(rel), pos.Line, got, typedef, wantKey)})
					}
				}
			}
		}
	}
	return issues, nil
}

// goEventIDFieldType normalizes an integer ID field type and reports whether
// it is a slice, whose element type is what decodes each JSON value. The
// boolean is false for non-integer fields, which are not ids.
func goEventIDFieldType(expr ast.Expr, typeDefs map[string]ast.Expr) (string, bool, bool) {
	isSlice := false
	if array, ok := expr.(*ast.ArrayType); ok {
		expr = array.Elt
		isSlice = true
	}
	got := normalizeGoTypeExprCanonical(expr, typeDefs, map[string]struct{}{})
	switch got {
	case "int32", "int64", "uint8", "uint16", "uint32", "uint64":
		return got, isSlice, true
	}
	return got, isSlice, false
}

func checkEventCoverage(repoRoot, headerDir string) ([]issue, error) {
	path := filepath.Join(headerDir, "MaaFramework", "MaaMsg.h")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	messages := map[string]bool{}
	for name, raw := range parseCDefineExprs(removeCComments(string(data))) {
		if !strings.HasPrefix(name, "MaaMsg_") {
			continue
		}
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")") {
			raw = strings.TrimSpace(raw[1 : len(raw)-1])
		}
		text, err := strconv.Unquote(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: unsupported event message %s", path, name)
		}
		if messages[text] {
			return nil, fmt.Errorf("%s: duplicate event message %s", path, text)
		}
		messages[text] = true
	}
	fset := token.NewFileSet()
	source := filepath.Join(repoRoot, "event.go")
	f, err := parser.ParseFile(fset, source, nil, 0)
	if err != nil {
		return nil, err
	}
	events := map[string]string{}
	dispatch := map[string]bool{}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "Event") || strings.HasPrefix(name.Name, "EventStatus") {
					continue
				}
				if i >= len(vs.Values) {
					return nil, fmt.Errorf("unsupported event constant %s", name.Name)
				}
				expr := vs.Values[i]
				if call, ok := expr.(*ast.CallExpr); ok {
					callee, ok := call.Fun.(*ast.Ident)
					if !ok || callee.Name != "Event" || len(call.Args) != 1 {
						return nil, fmt.Errorf("unsupported event constant %s", name.Name)
					}
					expr = call.Args[0]
				}
				lit, ok := expr.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return nil, fmt.Errorf("unsupported event constant %s", name.Name)
				}
				value, err := strconv.Unquote(lit.Value)
				if err != nil {
					return nil, err
				}
				events[name.Name] = value
			}
		}
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "handleRaw" {
			continue
		}
		eventName := ""
		for _, stmt := range fn.Body.List {
			assign, ok := stmt.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 2 || len(assign.Rhs) != 1 {
				continue
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				continue
			}
			callee, ok := call.Fun.(*ast.Ident)
			if !ok || callee.Name != "parseEvent" {
				continue
			}
			msg, ok := call.Args[0].(*ast.Ident)
			if !ok || msg.Name != "msg" {
				continue
			}
			if name, ok := assign.Lhs[0].(*ast.Ident); ok {
				eventName = name.Name
			}
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			if _, closure := node.(*ast.FuncLit); closure {
				return false
			}
			stmt, ok := node.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			call, ok := stmt.Tag.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return false
			}
			callee, ok := call.Fun.(*ast.Ident)
			if !ok || callee.Name != "Event" {
				return false
			}
			value, ok := call.Args[0].(*ast.Ident)
			if !ok || eventName == "" || value.Name != eventName {
				return false
			}
			for _, body := range stmt.Body.List {
				clause := body.(*ast.CaseClause)
				for _, label := range clause.List {
					if name, ok := label.(*ast.Ident); ok && events[name.Name] != "" {
						// Empty cases do not implement dispatch.
						if len(clause.Body) > 0 {
							dispatch[name.Name] = true
						}
					}
				}
			}
			return false
		})
	}
	supported := map[string]bool{}
	issues := []issue{}
	for _, name := range sortedPipelineKeys(events) {
		event := events[name]
		suffixes := []string{".Starting", ".Succeeded", ".Failed"}
		switch event {
		case "Node.Transition":
			suffixes = []string{""}
		case "Tasker.Task", "Context.Task", "Node.PipelineNode", "Node.RecognitionNode", "Node.ActionNode",
			"Node.NextList", "Node.Recognition", "Node.Action", "Node.WaitFreezes":
			suffixes = append(suffixes, ".Cancelled")
		}
		for _, suffix := range suffixes {
			msg := event + suffix
			supported[msg] = true
			if !messages[msg] {
				issues = append(issues, issue{section: sectionEvents, message: "Go event message absent from C: " + msg})
			}
		}
		if !dispatch[name] {
			issues = append(issues, issue{section: sectionEvents, message: "Go event missing dispatch: " + name})
		}
	}
	for _, msg := range sortedPipelineKeys(messages) {
		// Framework delivers these six notifications exclusively through the native
		// plugin ABI. Resource, controller, and tasker sinks cannot receive them.
		switch msg {
		case "Resource.Created", "Resource.Destroying", "Controller.Created", "Controller.Destroying", "Tasker.Created", "Tasker.Destroying":
			continue
		}
		if !supported[msg] {
			issues = append(issues, issue{section: sectionEvents, message: "C event message missing in Go: " + msg})
		}
	}
	return issues, nil
}
