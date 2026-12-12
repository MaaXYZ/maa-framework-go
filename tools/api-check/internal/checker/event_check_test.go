package checker

import (
	"path/filepath"
	"strings"
	"testing"
)

const eventFixtureGo = `package maa
type Event string
const EventNodeAction = Event("Node.Action")
func (c *callback) handleRaw(handle uintptr, msg string, detail []byte) {
 name, status := parseEvent(msg)
 switch Event(name) { case EventNodeAction: handleNodeAction(c.sink, handle, status, detail) }
}
`

const eventFixtureHeader = `#define MaaMsg_Node_Action_Starting ("Node.Action.Starting")
#define MaaMsg_Node_Action_Succeeded ("Node.Action.Succeeded")
#define MaaMsg_Node_Action_Failed ("Node.Action.Failed")
#define MaaMsg_Node_Action_Cancelled ("Node.Action.Cancelled")
`

func TestEventCoverage(t *testing.T) {
	for _, tt := range []struct {
		name, source, header, want, wantErr string
	}{
		{"matching", eventFixtureGo, eventFixtureHeader, "", ""},
		{"new native event", eventFixtureGo, eventFixtureHeader + "#define MaaMsg_New (\"Node.New.Starting\")\n", "C event message missing in Go: Node.New.Starting", ""},
		{"removed native message", eventFixtureGo, strings.Replace(eventFixtureHeader, "#define MaaMsg_Node_Action_Failed (\"Node.Action.Failed\")", "", 1), "Go event message absent from C: Node.Action.Failed", ""},
		{"empty dispatch", strings.Replace(eventFixtureGo, "handleNodeAction(c.sink, handle, status, detail)", "", 1), eventFixtureHeader, "Go event missing dispatch: EventNodeAction", ""},
		{"wrong switch", strings.Replace(eventFixtureGo, "Event(name)", "Event(\"Node.Action\")", 1), eventFixtureHeader, "Go event missing dispatch: EventNodeAction", ""},
		{"wrong parsed input", strings.Replace(eventFixtureGo, "parseEvent(msg)", "parseEvent(\"Node.Action.Starting\")", 1), eventFixtureHeader, "Go event missing dispatch: EventNodeAction", ""},
		{"unused closure", strings.Replace(eventFixtureGo, "switch Event(name)", "_ = func() { switch Event(name)", 1) + "}\n", eventFixtureHeader, "Go event missing dispatch: EventNodeAction", ""},
		{"unsupported C expression", eventFixtureGo, "#define MaaMsg_New helper()\n", "", "unsupported event message"},
		{"duplicate C message", eventFixtureGo, eventFixtureHeader + "#define MaaMsg_Duplicate (\"Node.Action.Starting\")\n", "", "duplicate event message"},
		{"unsupported Go expression", strings.Replace(eventFixtureGo, "Event(\"Node.Action\")", "makeEvent()", 1), eventFixtureHeader, "", "unsupported event constant"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			headerDir := filepath.Join(root, "headers")
			writeFixtureFile(t, filepath.Join(root, "event.go"), tt.source)
			writeFixtureFile(t, filepath.Join(headerDir, "MaaFramework", "MaaMsg.h"), tt.header)
			issues, err := checkEventCoverage(root, headerDir)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" && len(issues) != 0 || tt.want != "" && !strings.Contains(issueText(issues), tt.want) {
				t.Fatalf("issues = %v, want %q", issues, tt.want)
			}
		})
	}
}

// The fixture mirrors the native id typedefs: each one resolves to int64_t, so
// a Go detail field declaring uint64 must be reported.
const eventIDFixtureHeader = `typedef int64_t MaaId;
typedef MaaId MaaCtrlId;
typedef MaaId MaaResId;
typedef MaaId MaaTaskId;
typedef MaaId MaaRecoId;
typedef MaaId MaaActId;
typedef MaaId MaaNodeId;
typedef MaaId MaaWfId;
`

const eventIDFixtureGo = `package maa

type ExecutionRef struct {
	Kind string ` + "`json:\"kind\"`" + `
	ID   int64  ` + "`json:\"id\"`" + `
}

type TaskerTaskDetail struct {
	TaskID int64 ` + "`json:\"task_id\"`" + `
}

type NodeWaitFreezesDetail struct {
	TaskID  int64   ` + "`json:\"task_id\"`" + `
	WfID    int64   ` + "`json:\"wf_id\"`" + `
	RecoIDs []int64 ` + "`json:\"reco_ids,omitempty\"`" + `
	Elapsed uint64  ` + "`json:\"elapsed,omitempty\"`" + `
}

type customID int64

type AliasedNodeDetail struct {
	NodeID customID ` + "`json:\"node_id\"`" + `
}
`

func TestEventDetailIDTypes(t *testing.T) {
	for _, tt := range []struct {
		name   string
		source string
		want   string
	}{
		{"matching", eventIDFixtureGo, ""},
		{
			name:   "uint64 task id",
			source: strings.Replace(eventIDFixtureGo, "TaskID int64 `json:\"task_id\"`", "TaskID uint64 `json:\"task_id\"`", 1),
			want:   "event detail ID type mismatch: TaskerTaskDetail.TaskID",
		},
		{
			name:   "uint64 reco id",
			source: strings.Replace(eventIDFixtureGo, "RecoIDs []int64", "RecoIDs []uint64", 1),
			want:   "event detail ID type mismatch: NodeWaitFreezesDetail.RecoIDs",
		},
		{
			name:   "named type resolves to its underlying width",
			source: strings.Replace(eventIDFixtureGo, "type customID int64", "type customID uint64", 1),
			want:   "event detail ID type mismatch: AliasedNodeDetail.NodeID",
		},
		{
			name:   "scalar reco ids",
			source: strings.Replace(eventIDFixtureGo, "RecoIDs []int64 `json:\"reco_ids,omitempty\"`", "RecoIDs int64 `json:\"reco_ids,omitempty\"`", 1),
			want:   "event detail ID field NodeWaitFreezesDetail.RecoIDs decodes reco_ids as a scalar",
		},
		{
			name:   "slice scalar id",
			source: strings.Replace(eventIDFixtureGo, "TaskID int64 `json:\"task_id\"`", "TaskID []int64 `json:\"task_id\"`", 1),
			want:   "event detail ID field TaskerTaskDetail.TaskID decodes task_id as a slice",
		},
		{
			name:   "unrecognized id key",
			source: strings.Replace(eventIDFixtureGo, "`json:\"wf_id\"`", "`json:\"wait_id\"`", 1),
			want:   `event detail ID field NodeWaitFreezesDetail.WfID has unrecognized JSON key "wait_id"`,
		},
		{
			name:   "non id numeric field stays unchecked",
			source: strings.Replace(eventIDFixtureGo, "Elapsed uint64", "Elapsed int64", 1),
			want:   "",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			headerDir := filepath.Join(root, "headers")
			writeFixtureFile(t, filepath.Join(root, "event.go"), tt.source)
			writeFixtureFile(t, filepath.Join(headerDir, "MaaFramework", "MaaDef.h"), eventIDFixtureHeader)
			issues, err := checkEventDetailIDTypes(root, headerDir)
			if err != nil {
				t.Fatal(err)
			}
			got := issueText(issues)
			if tt.want == "" && len(issues) != 0 {
				t.Fatalf("issues = %v, want none", issues)
			}
			if tt.want != "" && !strings.Contains(got, tt.want) {
				t.Fatalf("issues = %q, want %q", got, tt.want)
			}
		})
	}
}

// The expected type follows the header instead of a hardcoded int64: a release
// that widened MaaId would report the Go int64 fields as mismatched.
func TestEventDetailIDTypesFollowsHeaderTypedefs(t *testing.T) {
	root := t.TempDir()
	headerDir := filepath.Join(root, "headers")
	writeFixtureFile(t, filepath.Join(root, "event.go"), eventIDFixtureGo)
	writeFixtureFile(t, filepath.Join(headerDir, "MaaFramework", "MaaDef.h"),
		strings.Replace(eventIDFixtureHeader, "int64_t MaaId", "uint64_t MaaId", 1))
	issues, err := checkEventDetailIDTypes(root, headerDir)
	if err != nil {
		t.Fatal(err)
	}
	got := issueText(issues)
	if !strings.Contains(got, "event detail ID type mismatch: TaskerTaskDetail.TaskID at") ||
		!strings.Contains(got, "go=int64 native=MaaTaskId(uint64)") {
		t.Fatalf("issues = %q, want a uint64 typedef mismatch", got)
	}
}

func TestEventDetailIDTypesRequiresHeaderTypedefs(t *testing.T) {
	root := t.TempDir()
	headerDir := filepath.Join(root, "headers")
	writeFixtureFile(t, filepath.Join(root, "event.go"), eventIDFixtureGo)
	writeFixtureFile(t, filepath.Join(headerDir, "MaaFramework", "MaaDef.h"), "")
	issues, err := checkEventDetailIDTypes(root, headerDir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(issueText(issues), "cannot resolve native MaaTaskId") {
		t.Fatalf("issues = %q, want an unresolved typedef report", issueText(issues))
	}
}
