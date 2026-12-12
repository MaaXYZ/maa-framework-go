package maa

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

type eventCallback struct {
	id    uint64
	sink  any
	owner *handleState
}

var (
	lastestEventCallbackID uint64
	eventCallbacks         = make(map[uint64]eventCallback)
	eventCallbacksMutex    sync.RWMutex
)

func registerEventCallback(sink any, owner ...*handleState) uint64 {
	id := atomic.AddUint64(&lastestEventCallbackID, 1)

	cb := eventCallback{
		id:   id,
		sink: sink,
	}
	if len(owner) != 0 {
		cb.owner = owner[0]
	}
	eventCallbacksMutex.Lock()
	eventCallbacks[id] = cb
	eventCallbacksMutex.Unlock()

	return id
}

func unregisterEventCallback(id uint64) {
	eventCallbacksMutex.Lock()
	delete(eventCallbacks, id)
	eventCallbacksMutex.Unlock()
}

// Event identifies a MaaFramework notification such as Resource.Loading.
// Most events append a status suffix. Node.Transition uses its name directly.
type Event string

// String returns the event family name itself, without a status suffix.
func (e Event) String() string {
	return string(e)
}

// Starting returns the notification name reported when the operation starts:
// the family name plus ".Starting".
func (e Event) Starting() string {
	return string(e) + ".Starting"
}

// Succeeded returns the notification name reported when the operation
// succeeds: the family name plus ".Succeeded".
func (e Event) Succeeded() string {
	return string(e) + ".Succeeded"
}

// Failed returns the notification name reported when the operation fails:
// the family name plus ".Failed".
func (e Event) Failed() string {
	return string(e) + ".Failed"
}

// Cancelled returns the notification name for an externally stopped operation.
func (e Event) Cancelled() string { return string(e) + ".Cancelled" }

// MaaFramework notification event families delivered to resource, controller, tasker, and context sinks:
//
//   - EventResourceLoading: loading resource content; details decode as
//     ResourceLoadingDetail.
//   - EventControllerAction: running a controller action; ControllerActionDetail.
//   - EventTaskerTask: running a pipeline task; TaskerTaskDetail.
//   - EventNodePipelineNode: a node of a running pipeline task;
//     NodePipelineNodeDetail.
//   - EventNodeRecognitionNode, EventNodeActionNode: the dedicated
//     recognition-only and action-only task types posted via
//     Tasker.PostRecognition and Tasker.PostAction; NodeRecognitionNodeDetail
//     and NodeActionNodeDetail.
//   - EventNodeNextList: scanning a node's next list; NodeNextListDetail.
//   - EventNodeRecognition, EventNodeAction: a recognition or action step
//     within a node; NodeRecognitionDetail and NodeActionDetail.
//   - EventContextTask: a task invoked through a context; ContextTaskDetail.
//   - EventNodeTransition: a scheduler edge without a status suffix; NodeTransitionDetail.
//   - EventNodeWaitFreezes: see its own comment below.
//
// Context and task families can also report Cancelled. TaskerTaskDetail.Status
// carries the authoritative terminal status, including cancellation delivered
// under a Succeeded or Failed name. Controller actions report Starting and
// Succeeded only for focused actions and report Failed for all failures.
// Plugin-only lifecycle notifications are delivered by the native plugin ABI.
// Events with an unknown family name
// are ignored, and an event whose details fail to decode is dropped without
// invoking the sink. Detail payloads are decoded leniently: keys upstream
// adds beyond the documented detail fields are ignored.
const (
	EventResourceLoading  = Event("Resource.Loading")
	EventControllerAction = Event("Controller.Action")
	EventTaskerTask       = Event("Tasker.Task")
	EventContextTask      = Event("Context.Task")
	// EventNodeTransition is a standalone notification without a status suffix.
	EventNodeTransition      = Event("Node.Transition")
	EventNodePipelineNode    = Event("Node.PipelineNode")
	EventNodeRecognitionNode = Event("Node.RecognitionNode")
	EventNodeActionNode      = Event("Node.ActionNode")
	EventNodeNextList        = Event("Node.NextList")
	EventNodeRecognition     = Event("Node.Recognition")
	EventNodeAction          = Event("Node.Action")
	// EventNodeWaitFreezes identifies wait-freezes lifecycle events: a single
	// Starting when the wait loop is entered and a terminal notification on
	// completion. There are no per-iteration progress events.
	EventNodeWaitFreezes = Event("Node.WaitFreezes")
)

// EventStatus represents the current state of an event
type EventStatus int

// Event status constants
const (
	EventStatusUnknown EventStatus = iota
	EventStatusStarting
	EventStatusSucceeded
	EventStatusFailed
	EventStatusCancelled
)

// ResourceLoadingDetail contains information about resource loading events
type ResourceLoadingDetail struct {
	// Terminal notifications and completed load snapshots include status and diagnostics.
	Status Status           `json:"status,omitempty"`
	Errors []map[string]any `json:"errors,omitempty"`
	ResID  int64            `json:"res_id"`
	Hash   string           `json:"hash"`
	Path   string           `json:"path"`
	// Type is the kind of load the event reports: the upstream PostPathType
	// serialized as its value name, one of "Bundle", "OcrModel", "Pipeline",
	// or "Image".
	Type string `json:"type"`
}

// ControllerActionDetail contains information about controller action events
type ControllerActionDetail struct {
	CtrlID int64          `json:"ctrl_id"`
	UUID   string         `json:"uuid"`
	Action string         `json:"action"`
	Param  map[string]any `json:"param"`
	Info   map[string]any `json:"info"`
}

// TaskerTaskDetail contains information about tasker task events
type TaskerTaskDetail struct {
	// Status is authoritative on terminal notifications. The native runtime can
	// deliver StatusCancelled under a Succeeded or Failed event name.
	Status Status `json:"status,omitempty"`
	Reason string `json:"reason,omitempty"`
	TaskID int64  `json:"task_id"`
	Entry  string `json:"entry"`
	UUID   string `json:"uuid"`
	Hash   string `json:"hash"`
}

// ExecutionRef identifies the execution responsible for a context event.
type ExecutionRef struct {
	Kind string `json:"kind"`
	ID   int64  `json:"id"`
}

// ContextEventDetail correlates a context notification with its parent task
// and operation. Reason is set on terminal notifications and transitions.
type ContextEventDetail struct {
	ContextID    int64         `json:"context_id"`
	ParentTaskID int64         `json:"parent_task_id"`
	TaskParent   *ExecutionRef `json:"task_parent"`
	Parent       *ExecutionRef `json:"parent"`
	Reason       string        `json:"reason,omitempty"`
}

// ContextTaskDetail describes a child task invoked through a context.
type ContextTaskDetail struct {
	ContextEventDetail
	TaskID int64  `json:"task_id"`
	Entry  string `json:"entry"`
}

// NodeTransitionDetail describes a scheduler edge. FromNodeID is zero for entry.
type NodeTransitionDetail struct {
	ContextEventDetail
	TaskID        int64  `json:"task_id"`
	FromNodeID    int64  `json:"from_node_id"`
	ToNodeID      int64  `json:"to_node_id"`
	From          string `json:"from"`
	To            string `json:"to"`
	JumpBack      bool   `json:"jump_back,omitempty"`
	RecognitionID int64  `json:"reco_id,omitempty"`
}

// NodePipelineNodeDetail contains information about pipeline node events
type NodePipelineNodeDetail struct {
	ContextEventDetail
	NodeDetails        json.RawMessage `json:"node_details,omitempty"`
	RecognitionDetails json.RawMessage `json:"reco_details,omitempty"`
	ActionDetails      json.RawMessage `json:"action_details,omitempty"`
	TaskID             int64           `json:"task_id"`
	NodeID             int64           `json:"node_id"`
	Name               string          `json:"name"`
	Focus              any             `json:"focus"`
}

// NodeRecognitionNodeDetail contains information about recognition node events
type NodeRecognitionNodeDetail struct {
	ContextEventDetail
	NodeDetails        json.RawMessage `json:"node_details,omitempty"`
	RecognitionDetails json.RawMessage `json:"reco_details,omitempty"`
	ActionDetails      json.RawMessage `json:"action_details,omitempty"`
	TaskID             int64           `json:"task_id"`
	NodeID             int64           `json:"node_id"`
	Name               string          `json:"name"`
	Focus              any             `json:"focus"`
}

// NodeActionNodeDetail contains information about action node events
type NodeActionNodeDetail struct {
	ContextEventDetail
	NodeDetails        json.RawMessage `json:"node_details,omitempty"`
	RecognitionDetails json.RawMessage `json:"reco_details,omitempty"`
	ActionDetails      json.RawMessage `json:"action_details,omitempty"`
	TaskID             int64           `json:"task_id"`
	NodeID             int64           `json:"node_id"`
	Name               string          `json:"name"`
	Focus              any             `json:"focus"`
}

// NodeNextListDetail contains information about node next list events
type NodeNextListDetail struct {
	ContextEventDetail
	ListID        int64      `json:"list_id"`
	NodeID        int64      `json:"node_id"`
	Round         uint64     `json:"round"`
	ListType      string     `json:"list_type"`
	SelectedIndex *int       `json:"selected_index,omitempty"`
	RecognitionID int64      `json:"reco_id,omitempty"`
	TaskID        int64      `json:"task_id"`
	Name          string     `json:"name"`
	List          []NextItem `json:"list"`
	Focus         any        `json:"focus"`
}

// NodeRecognitionDetail contains information about node recognition events
type NodeRecognitionDetail struct {
	ContextEventDetail
	Pipeline           json.RawMessage `json:"pipeline,omitempty"`
	Anchor             string          `json:"anchor,omitempty"`
	RecognitionDetails json.RawMessage `json:"reco_details,omitempty"`
	TaskID             int64           `json:"task_id"`
	RecognitionID      int64           `json:"reco_id"`
	Name               string          `json:"name"`
	Focus              any             `json:"focus"`
}

// NodeActionDetail contains information about node action events
type NodeActionDetail struct {
	ContextEventDetail
	Pipeline      json.RawMessage `json:"pipeline,omitempty"`
	RecognitionID int64           `json:"reco_id,omitempty"`
	ActionDetails json.RawMessage `json:"action_details,omitempty"`
	TaskID        int64           `json:"task_id"`
	ActionID      int64           `json:"action_id"`
	Name          string          `json:"name"`
	Focus         any             `json:"focus"`
}

// NodeWaitFreezesDetail contains wait-freezes lifecycle data.
// Param retains native JSON values. RecoIDs and Elapsed are supplied on
// completion: the Starting payload carries neither key, and both the
// Succeeded and Failed payloads attach them. Phase reports which
// wait-freezes stage fired: "pre", "repeat", or "post" for a pipeline node's
// stages, or "context" for a wait started via Context.WaitFreezes. Elapsed is
// measured in milliseconds.
type NodeWaitFreezesDetail struct {
	ContextEventDetail
	TaskID  int64          `json:"task_id"`
	WfID    int64          `json:"wf_id"`
	Name    string         `json:"name"`
	Phase   string         `json:"phase"`
	ROI     Rect           `json:"roi"`
	Param   map[string]any `json:"param"`
	RecoIDs []int64        `json:"reco_ids,omitempty"`
	Elapsed uint64         `json:"elapsed,omitempty"`
	Focus   any            `json:"focus"`
}

// ContextTaskEventSink optionally receives child task lifecycle events.
type ContextTaskEventSink interface {
	OnContextTask(ctx *Context, event EventStatus, detail ContextTaskDetail)
}

// NodeTransitionEventSink optionally receives scheduler transitions.
type NodeTransitionEventSink interface {
	OnNodeTransition(ctx *Context, detail NodeTransitionDetail)
}

// ContextWaitFreezesEventSink optionally adds Node.WaitFreezes handling to a
// ContextEventSink. Existing sinks do not need to implement this interface.
type ContextWaitFreezesEventSink interface {
	OnNodeWaitFreezes(ctx *Context, event EventStatus, detail NodeWaitFreezesDetail)
}

func handleNodeWaitFreezes(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextWaitFreezesEventSink)
	if !ok {
		return
	}
	var detail NodeWaitFreezesDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}
	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeWaitFreezes(ctx, status, detail)
}

func dispatchContextDetail[T any](handle uintptr, data []byte, notify func(*Context, T)) {
	var detail T
	if err := unmarshalJSON(data, &detail); err != nil {
		return
	}
	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	notify(ctx, detail)
}

func parseEvent(msg string) (name string, status EventStatus) {
	lastDot := strings.LastIndexByte(msg, '.')

	if lastDot == -1 {
		return msg, EventStatusUnknown
	}

	switch msg[lastDot:] {
	case ".Cancelled":
		return msg[:lastDot], EventStatusCancelled
	case ".Starting":
		return msg[:lastDot], EventStatusStarting
	case ".Succeeded":
		return msg[:lastDot], EventStatusSucceeded
	case ".Failed":
		return msg[:lastDot], EventStatusFailed
	default:
		return msg, EventStatusUnknown
	}
}

func handleResourceLoading(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ResourceEventSink)
	if !ok {
		return
	}

	var detail ResourceLoadingDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	res := borrowResource(handle)
	if res == nil {
		state := newExternalHandleState(handle)
		res = &Resource{handle: handle, state: state}
		defer state.expire()
	}
	done, err := res.state.beginCallback()
	if err != nil {
		return
	}
	defer done()
	s.OnResourceLoading(res, status, detail)
}

func handleControllerAction(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ControllerEventSink)
	if !ok {
		return
	}

	var detail ControllerActionDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctrl := borrowController(handle)
	if ctrl == nil {
		state := newExternalHandleState(handle)
		ctrl = &Controller{handle: handle, state: state}
		defer state.expire()
	}
	done, err := ctrl.state.beginCallback()
	if err != nil {
		return
	}
	defer done()
	s.OnControllerAction(ctrl, status, detail)
}

func handleTaskerTask(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(TaskerEventSink)
	if !ok {
		return
	}

	var detail TaskerTaskDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	tasker := borrowTasker(handle)
	if tasker == nil {
		scope := newContextState()
		state := &taskerState{handleState: newExternalHandleState(handle), external: true, scope: scope}
		scope.track(state.handleState)
		tasker = &Tasker{handle: handle, state: state}
		defer scope.invalidate()
	}
	done, err := tasker.state.beginCallback()
	if err != nil {
		return
	}
	defer done()
	s.OnTaskerTask(tasker, status, detail)
}

func handleNodePipelineNode(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodePipelineNodeDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodePipelineNode(ctx, status, detail)
}

func handleNodeRecognitionNode(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodeRecognitionNodeDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeRecognitionNode(ctx, status, detail)
}

func handleNodeActionNode(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodeActionNodeDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeActionNode(ctx, status, detail)
}

func handleNodeNextList(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodeNextListDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeNextList(ctx, status, detail)
}

func handleNodeRecognition(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodeRecognitionDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeRecognition(ctx, status, detail)
}

func handleNodeAction(sink any, handle uintptr, status EventStatus, detailsJSON []byte) {
	s, ok := sink.(ContextEventSink)
	if !ok {
		return
	}

	var detail NodeActionDetail
	if err := unmarshalJSON(detailsJSON, &detail); err != nil {
		return
	}

	ctx := newCallbackContext(handle)
	if ctx == nil {
		return
	}
	defer ctx.invalidate()
	s.OnNodeAction(ctx, status, detail)
}

func (c *eventCallback) handleRaw(handle uintptr, msg string, detailsJSON []byte) {
	if c.sink == nil {
		return
	}

	eventName, eventStatus := parseEvent(msg)
	switch Event(eventName) {
	case EventNodeTransition:
		if sink, ok := c.sink.(NodeTransitionEventSink); ok && eventStatus == EventStatusUnknown {
			dispatchContextDetail(handle, detailsJSON, sink.OnNodeTransition)
		}
	case EventContextTask:
		if sink, ok := c.sink.(ContextTaskEventSink); ok {
			dispatchContextDetail(handle, detailsJSON, func(ctx *Context, d ContextTaskDetail) { sink.OnContextTask(ctx, eventStatus, d) })
		}
	case EventResourceLoading:
		handleResourceLoading(c.sink, handle, eventStatus, detailsJSON)
	case EventControllerAction:
		handleControllerAction(c.sink, handle, eventStatus, detailsJSON)
	case EventTaskerTask:
		handleTaskerTask(c.sink, handle, eventStatus, detailsJSON)
	case EventNodePipelineNode:
		handleNodePipelineNode(c.sink, handle, eventStatus, detailsJSON)
	case EventNodeRecognitionNode:
		handleNodeRecognitionNode(c.sink, handle, eventStatus, detailsJSON)

	case EventNodeActionNode:
		handleNodeActionNode(c.sink, handle, eventStatus, detailsJSON)

	case EventNodeNextList:
		handleNodeNextList(c.sink, handle, eventStatus, detailsJSON)

	case EventNodeRecognition:
		handleNodeRecognition(c.sink, handle, eventStatus, detailsJSON)

	case EventNodeAction:
		handleNodeAction(c.sink, handle, eventStatus, detailsJSON)

	case EventNodeWaitFreezes:
		handleNodeWaitFreezes(c.sink, handle, eventStatus, detailsJSON)
	default:
		// do nothing
	}
}

// handle uintptr:
// - Tasker handle for MaaTasker event
// - Resource handle for MaaResource event
// - Controller handle for MaaController event
// - Context handle for MaaContext event
func _MaaEventCallbackAgent(handle uintptr, message, detailsJson *byte, transArg uintptr) uintptr {
	// Here, we are simply passing the uint64 value as a pointer
	// and will not actually dereference this pointer.
	id := uint64(transArg)

	eventCallbacksMutex.RLock()
	cb, exists := eventCallbacks[id]
	eventCallbacksMutex.RUnlock()

	if !exists || cb.sink == nil {
		return 0
	}
	if cb.owner != nil {
		done, err := cb.owner.beginCallback()
		if err != nil {
			return 0
		}
		defer done()
	}

	cb.handleRaw(
		handle,
		// Event message is consumed immediately in this stack frame.
		cStringToStringNoCopy(message),
		cStringToBytes(detailsJson),
	)
	return 0
}

func cStringToString(b *byte) string {
	if b == nil {
		return ""
	}

	// Keep copy semantics for user-facing callback arguments.
	return string(cStringToBytes(b))
}

func cStringToStringNoCopy(b *byte) string {
	if b == nil {
		return ""
	}

	return unsafe.String(b, cStringLen(b))
}

func cStringToBytes(b *byte) []byte {
	if b == nil {
		return nil
	}

	return unsafe.Slice(b, cStringLen(b))
}

func cStringLen(b *byte) int {
	ptr := unsafe.Pointer(b)
	length := 0

	for {
		if *(*byte)(ptr) == 0 {
			break
		}
		ptr = unsafe.Add(ptr, 1)
		length++
	}

	return length
}
