package maa

import (
	"errors"
	"fmt"
	"image"
	"unsafe"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/buffer"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/native"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/store"
)

// Resource manages the loading and configuration of resources required by Tasker.
// It handles pipeline definitions, OCR models, images, and inference device settings.
// Resource also provides registration of custom recognitions and actions.
//
// A Resource created with NewResource owns its native handle and should be
// destroyed with Destroy when no longer needed. Resource changes such as
// option changes and PostBundle, PostPipeline, PostOcrModel, and PostImage
// loads are not serialized by this wrapper; callers must serialize them.
type Resource struct {
	handle uintptr
	state  *handleState
	owned  bool
}

// NewResource creates a new resource.
func NewResource() (*Resource, error) {
	handle := native.MaaResourceCreate()
	if handle == 0 {
		return nil, errors.New("failed to create resource")
	}

	store.ResStore.Lock()
	store.ResStore.Set(handle, store.ResStoreValue{
		SinkIDToEventCallbackID:     make(map[int64]uint64),
		CustomRecognizersCallbackID: make(map[string]uint64),
		CustomActionsCallbackID:     make(map[string]uint64),
	})
	store.ResStore.Unlock()

	var state *handleState
	state = newHandleState(handle, func(handle uintptr) {
		store.ResStore.Lock()
		value := store.ResStore.Get(handle)
		for _, id := range value.SinkIDToEventCallbackID {
			unregisterEventCallback(id)
		}
		for _, id := range value.CustomRecognizersCallbackID {
			unregisterCustomRecognition(id)
		}
		for _, id := range value.CustomActionsCallbackID {
			unregisterCustomAction(id)
		}
		store.ResStore.Del(handle)
		store.ResStore.Unlock()
		native.MaaResourceDestroy(handle)
		resourceStates.CompareAndDelete(handle, state)
	})
	state.jobStatus = func(handle uintptr, id int64) Status {
		return Status(native.MaaResourceStatus(handle, id))
	}
	// Clear refuses a running loader. Only probe when immediately closing, since
	// a successful probe also clears resource contents.
	state.idleProbe = func(handle uintptr) bool { return native.MaaResourceClear(handle) }
	resourceStates.Store(handle, state)
	return &Resource{handle: handle, state: state, owned: true}, nil
}

// Destroy closes the resource once; repeated successful calls are safe. It
// returns ErrBound while a tasker uses it or an AgentClient retains it,
// ErrInUse while a call or job is active — even if the returned Job was
// discarded — ErrInCallback when called from one of its callbacks, and
// ErrBorrowed when called on a getter or callback view. A successful Destroy
// returns after native cleanup and prevents subsequent user callbacks.
func (r *Resource) Destroy() error {
	if r == nil || !r.owned {
		return ErrBorrowed
	}
	return r.state.close()
}

func (r *Resource) setOption(key native.MaaResOption, value unsafe.Pointer, valSize uintptr) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if native.MaaResourceSetOption(
		r.handle,
		key,
		value,
		uint64(valSize),
	) {
		return nil
	}
	return fmt.Errorf("failed to set resource option: %v", key)
}

func (r *Resource) setInferenceDevice(device native.MaaInferenceDevice) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if err := r.setOption(
		native.MaaResOption_InferenceDevice,
		unsafe.Pointer(&device),
		unsafe.Sizeof(device),
	); err != nil {
		return fmt.Errorf("failed to set inference device: %w", err)
	}
	return nil
}

func (r *Resource) setInferenceExecutionProvider(ep native.MaaInferenceExecutionProvider) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if err := r.setOption(
		native.MaaResOption_InferenceExecutionProvider,
		unsafe.Pointer(&ep),
		unsafe.Sizeof(ep),
	); err != nil {
		return fmt.Errorf("failed to set inference execution provider: %w", err)
	}
	return nil
}

func (r *Resource) setInference(ep native.MaaInferenceExecutionProvider, deviceID native.MaaInferenceDevice) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if err := r.setInferenceExecutionProvider(ep); err != nil {
		return err
	}
	if err := r.setInferenceDevice(deviceID); err != nil {
		return err
	}
	return nil
}

// UseCPU selects the CPU execution provider for inference.
//
// Inference options are applied when a Post* load runs, so set them before
// loading a model. A later change takes effect at the next load for model
// sessions created afterwards; already created sessions keep their provider.
// Switching to or from NCNN after any Post* load starts requires Clear first,
// including switching back to CPU. ONNX Runtime providers fall back to CPU
// when they cannot be initialized; NCNN has no ONNX Runtime fallback.
func (r *Resource) UseCPU() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	return r.setInference(native.MaaInferenceExecutionProvider_CPU, native.MaaInferenceDevice_CPU)
}

// InferenceDevice identifies the device used for inference: a GPU index or
// provider-specific id, or one of the InferenceDevice constants below. It is
// an alias of the native MaaInferenceDevice (int32 in MaaDef.h).
type InferenceDevice = native.MaaInferenceDevice

// Inference device values accepted by UseDirectml and UseWebgpu, mirroring
// MaaInferenceDeviceEnum in MaaDef.h. InferenceDeviceAuto asks the provider to
// select a device; UseDirectml interprets the other values as the DirectML
// adapter id from Win32 EnumAdapters1, and UseWebgpu as the WebGPU device id
// (ep.webgpuexecutionprovider.deviceId). GPU ids beyond 1 are expressed as
// plain integers. The upstream CPU value is not exported here; UseCPU selects
// that combination.
const (
	InferenceDeviceAuto InferenceDevice = -1
	InferenceDevice0    InferenceDevice = 0
	InferenceDevice1    InferenceDevice = 1
)

// UseDirectml selects the DirectML execution provider. deviceID is the
// DirectML adapter id from Win32 EnumAdapters1; use InferenceDeviceAuto for
// auto selection. See UseCPU for when the option takes effect.
func (r *Resource) UseDirectml(deviceID InferenceDevice) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	return r.setInference(native.MaaInferenceExecutionProvider_DirectML, deviceID)
}

// UseWebgpu selects the WebGPU execution provider. deviceID is the WebGPU
// device id (ep.webgpuexecutionprovider.deviceId); use InferenceDeviceAuto to
// let the framework choose, which selects device 0. The provider ships on
// Windows, Linux, and macOS and needs MaaFramework v5.14.3 or later. See UseCPU
// for when the option takes effect.
//
// With an earlier native library the value is not a known provider: loading
// logs an invalid provider and falls back to CPU instead of failing the set,
// matching how the other provider setters behave.
func (r *Resource) UseWebgpu(deviceID InferenceDevice) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	return r.setInference(native.MaaInferenceExecutionProvider_WebGPU, deviceID)
}

// UseNcnn selects NCNN CPU inference with MaaFramework v5.16 or later.
// It requires an Android library built with NCNN; other builds return an error.
// Call it before loading resources. After any Post* load starts, switching to
// or from NCNN requires Clear first.
//
// NCNN requires its packaged neural-network and OCR models and does not fall
// back to ONNX Runtime when those models are missing or cannot be loaded.
func (r *Resource) UseNcnn() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	return r.setInference(native.MaaInferenceExecutionProvider_NCNN, native.MaaInferenceDevice_CPU)
}

// UseAutoExecutionProvider lets the native library select the execution
// provider from the available ONNX Runtime hardware providers, falling back
// to CPU when none can be initialized. It never selects NCNN. See UseCPU for
// when the option takes effect and restrictions on switching away from NCNN.
func (r *Resource) UseAutoExecutionProvider() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	return r.setInference(native.MaaInferenceExecutionProvider_Auto, native.MaaInferenceDevice_Auto)
}

// RegisterCustomRecognition registers a custom recognition runner to the resource.
// The registered name is referenced by pipeline nodes via
// CustomRecognitionParam{CustomRecognition: name}.
//
// Common registration forms are:
//
// 1. A type that implements CustomRecognitionRunner.
//
//	type screenTextRecognition struct{}
//
//	func (screenTextRecognition) Run(ctx *Context, arg *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
//	...
//	}
//
//	err := res.RegisterCustomRecognition("ScreenText", screenTextRecognition{})
//
// 2. A named function adapted with CustomRecognitionFunc.
//
//	func runScreenText(ctx *Context, arg *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
//	...
//	}
//
//	err := res.RegisterCustomRecognition("ScreenText", CustomRecognitionFunc(runScreenText))
//
// 3. An inline function adapted with CustomRecognitionFunc.
//
//	err := res.RegisterCustomRecognition("ScreenText", CustomRecognitionFunc(
//	func(ctx *Context, arg *CustomRecognitionArg) (*CustomRecognitionResult, bool) {
//	...
//	},
//	))
//
// Use UnregisterCustomRecognition or ClearCustomRecognition to remove
// registrations. Use GetCustomRecognitionList to inspect the currently
// registered names.
//
// Registering a name that is already taken — by either a recognition or an
// action — is rejected by the native library and reported as an error. A nil
// runner, including a typed-nil CustomRecognitionFunc, is rejected before
// reaching the native library.
//
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) RegisterCustomRecognition(name string, recognition CustomRecognitionRunner) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	id, err := registerCustomRecognition(recognition)
	if err != nil {
		return err
	}

	ok := native.MaaResourceRegisterCustomRecognition(
		r.handle,
		name,
		_MaaCustomRecognitionCallbackAgent,
		// Here, we are simply passing the uint64 value as a pointer
		// and will not actually dereference this pointer.
		uintptr(id),
	)
	if !ok {
		unregisterCustomRecognition(id)
		return fmt.Errorf("failed to register custom recognition: %s", name)
	}

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		v.CustomRecognizersCallbackID[name] = id
	})
	return nil
}

// UnregisterCustomRecognition unregisters a runner added with RegisterCustomRecognition.
// A name absent from both the Go registry and the native resource is a no-op
// and returns nil. A name registered outside this wrapper returns an error
// and remains registered. In particular, registrations added by AgentClient.Connect
// are managed by the client and removed by AgentClient.Disconnect.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) UnregisterCustomRecognition(name string) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	var (
		found bool
		id    uint64
	)
	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		if storedID, ok := v.CustomRecognizersCallbackID[name]; ok {
			id = storedID
			found = true
		}
	})
	if !found {
		names, err := r.GetCustomRecognitionList()
		if err != nil {
			return err
		}
		for _, registered := range names {
			if registered == name {
				return fmt.Errorf("custom recognition is registered outside the Go resource wrapper: %s", name)
			}
		}
		return nil
	}
	if !native.MaaResourceUnregisterCustomRecognition(r.handle, name) {
		return fmt.Errorf("failed to unregister custom recognition: %s", name)
	}

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		delete(v.CustomRecognizersCallbackID, name)
	})
	unregisterCustomRecognition(id)
	return nil
}

// ClearCustomRecognition clears all custom recognition runners registered on the resource.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) ClearCustomRecognition() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	if !native.MaaResourceClearCustomRecognition(r.handle) {
		return errors.New("failed to clear custom recognition")
	}

	var ids []uint64
	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		for _, id := range v.CustomRecognizersCallbackID {
			ids = append(ids, id)
		}
		v.CustomRecognizersCallbackID = make(map[string]uint64)
	})
	for _, id := range ids {
		unregisterCustomRecognition(id)
	}
	return nil
}

// RegisterCustomAction registers a custom action runner to the resource.
// The registered name is referenced by pipeline nodes via
// CustomActionParam{CustomAction: name}.
//
// Common registration forms are:
//
// 1. A type that implements CustomActionRunner.
//
//	type closeDialogAction struct{}
//
//	func (closeDialogAction) Run(ctx *Context, arg *CustomActionArg) bool {
//	...
//	}
//
//	err := res.RegisterCustomAction("CloseDialog", closeDialogAction{})
//
// 2. A named function adapted with CustomActionFunc.
//
//	func runCloseDialog(ctx *Context, arg *CustomActionArg) bool {
//	...
//	}
//
//	err := res.RegisterCustomAction("CloseDialog", CustomActionFunc(runCloseDialog))
//
// 3. An inline function adapted with CustomActionFunc.
//
//	err := res.RegisterCustomAction("CloseDialog", CustomActionFunc(
//	func(ctx *Context, arg *CustomActionArg) bool {
//	...
//	},
//	))
//
// Use UnregisterCustomAction or ClearCustomAction to remove registrations.
// Use GetCustomActionList to inspect the currently registered names.
//
// Registering a name that is already taken — by either a recognition or an
// action — is rejected by the native library and reported as an error. A nil
// runner, including a typed-nil CustomActionFunc, is rejected before reaching
// the native library.
//
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) RegisterCustomAction(name string, action CustomActionRunner) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	id, err := registerCustomAction(action)
	if err != nil {
		return err
	}

	ok := native.MaaResourceRegisterCustomAction(
		r.handle,
		name,
		_MaaCustomActionCallbackAgent,
		// Here, we are simply passing the uint64 value as a pointer
		// and will not actually dereference this pointer.
		uintptr(id),
	)
	if !ok {
		unregisterCustomAction(id)
		return fmt.Errorf("failed to register custom action: %s", name)
	}

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		v.CustomActionsCallbackID[name] = id
	})
	return nil
}

// UnregisterCustomAction unregisters a runner added with RegisterCustomAction.
// A name absent from both the Go registry and the native resource is a no-op
// and returns nil. A name registered outside this wrapper returns an error
// and remains registered. In particular, registrations added by AgentClient.Connect
// are managed by the client and removed by AgentClient.Disconnect.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) UnregisterCustomAction(name string) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	var (
		found bool
		id    uint64
	)
	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		if storedID, ok := v.CustomActionsCallbackID[name]; ok {
			id = storedID
			found = true
		}
	})
	if !found {
		names, err := r.GetCustomActionList()
		if err != nil {
			return err
		}
		for _, registered := range names {
			if registered == name {
				return fmt.Errorf("custom action is registered outside the Go resource wrapper: %s", name)
			}
		}
		return nil
	}
	if !native.MaaResourceUnregisterCustomAction(r.handle, name) {
		return fmt.Errorf("failed to unregister custom action: %s", name)
	}

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		delete(v.CustomActionsCallbackID, name)
	})
	unregisterCustomAction(id)
	return nil
}

// ClearCustomAction clears all custom action runners registered on the resource.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) ClearCustomAction() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()
	if r.state.external {
		return ErrBorrowed
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	if !native.MaaResourceClearCustomAction(r.handle) {
		return errors.New("failed to clear custom action")
	}

	var ids []uint64
	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		for _, id := range v.CustomActionsCallbackID {
			ids = append(ids, id)
		}
		v.CustomActionsCallbackID = make(map[string]uint64)
	})
	for _, id := range ids {
		unregisterCustomAction(id)
	}
	return nil
}

// PostBundle asynchronously loads resource paths and returns a Job.
// This is an async operation that immediately returns a Job, which can be queried via status/wait.
// It returns an error and a terminal-failed job when the request cannot
// be submitted, for example when the underlying object is closed.
// Submitting a load clears the loaded state and the resource hash until the
// load completes.
func (r *Resource) PostBundle(path string) (*Job, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return failJob(useErr)
	}
	defer done()

	id := native.MaaResourcePostBundle(r.handle, path)
	if id == 0 {
		return failJob(errors.New("failed to post bundle"))
	}
	return newJob(id, r.status, r.wait, r.state), nil
}

// PostOcrModel asynchronously loads an OCR model directory and returns a Job.
// This is an async operation that immediately returns a Job, which can be queried via status/wait.
// It returns an error and a terminal-failed job when the request cannot
// be submitted, for example when the underlying object is closed.
// Submitting a load clears the loaded state and the resource hash until the
// load completes.
func (r *Resource) PostOcrModel(path string) (*Job, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return failJob(useErr)
	}
	defer done()

	id := native.MaaResourcePostOcrModel(r.handle, path)
	if id == 0 {
		return failJob(errors.New("failed to post ocr model"))
	}
	return newJob(id, r.status, r.wait, r.state), nil
}

// PostPipeline asynchronously loads a pipeline and returns a Job.
// Supports loading a directory or a single json/jsonc file.
// This is an async operation that immediately returns a Job, which can be queried via status/wait.
// It returns an error and a terminal-failed job when the request cannot
// be submitted, for example when the underlying object is closed.
// Submitting a load clears the loaded state and the resource hash until the
// load completes.
func (r *Resource) PostPipeline(path string) (*Job, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return failJob(useErr)
	}
	defer done()

	id := native.MaaResourcePostPipeline(r.handle, path)
	if id == 0 {
		return failJob(errors.New("failed to post pipeline"))
	}
	return newJob(id, r.status, r.wait, r.state), nil
}

// PostImage asynchronously loads image resources and returns a Job.
// Supports loading a directory or a single image file.
// This is an async operation that immediately returns a Job, which can be queried via status/wait.
// It returns an error and a terminal-failed job when the request cannot
// be submitted, for example when the underlying object is closed.
// Submitting a load clears the loaded state and the resource hash until the
// load completes.
func (r *Resource) PostImage(path string) (*Job, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return failJob(useErr)
	}
	defer done()

	id := native.MaaResourcePostImage(r.handle, path)
	if id == 0 {
		return failJob(errors.New("failed to post image"))
	}
	return newJob(id, r.status, r.wait, r.state), nil
}

func (r *Resource) overridePipeline(override string) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if native.MaaResourceOverridePipeline(r.handle, override) {
		return nil
	}
	return errors.New("failed to override pipeline")
}

// OverridePipeline overrides pipeline nodes.
// override can be a JSON string or any value that can be marshaled to JSON.
// The top level must be a JSON object keyed by node name; each value is a
// node definition object whose unspecified fields inherit the node's
// currently loaded definition. Keys starting with "$" are skipped, and
// defining the same node twice in one call is rejected. Invalid input returns
// an error.
func (r *Resource) OverridePipeline(override any) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	switch v := override.(type) {
	case string:
		return r.overridePipeline(v)
	case []byte:
		return r.overridePipeline(string(v))
	default:
		jsonBytes, err := marshalJSON(v)
		if err != nil {
			return fmt.Errorf("failed to marshal override: %w", err)
		}
		return r.overridePipeline(string(jsonBytes))
	}
}

// OverrideNext overrides the next list of a task by name.
// It sets the list directly and will create the node if it doesn't exist.
func (r *Resource) OverrideNext(name string, nextList []NextItem) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	list := buffer.NewStringListBuffer()
	defer list.Destroy()
	size := len(nextList)
	items := make([]*buffer.StringBuffer, size)
	for i := 0; i < size; i++ {
		items[i] = buffer.NewStringBuffer()
		items[i].Set(nextList[i].FormatName())
		list.Append(items[i])
	}
	defer func() {
		for _, item := range items {
			item.Destroy()
		}
	}()
	if native.MaaResourceOverrideNext(r.handle, name, list.Handle()) {
		return nil
	}
	return errors.New("failed to override next")
}

// OverrideImage overrides the image data for the specified image name.
func (r *Resource) OverrideImage(imageName string, image image.Image) error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	img, err := buffer.NewImageBuffer()
	if err != nil {
		return err
	}
	defer img.Destroy()
	if err := img.Set(image); err != nil {
		return err
	}
	if native.MaaResourceOverrideImage(r.handle, imageName, img.Handle()) {
		return nil
	}
	return errors.New("failed to override image")
}

// GetNodeJSON gets the task definition JSON of a node by name.
// It returns an error when the name is unknown.
func (r *Resource) GetNodeJSON(name string) (string, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return "", useErr
	}
	defer done()

	buf := buffer.NewStringBuffer()
	defer buf.Destroy()
	ok := native.MaaResourceGetNodeData(r.handle, name, buf.Handle())
	if !ok {
		return "", fmt.Errorf("failed to get node data: %s", name)
	}
	return buf.Get(), nil
}

// GetNode returns the node definition by name.
// It fetches the node JSON via GetNodeJSON and unmarshals it into a Node
// struct. The returned node has Name set to the requested name and Attach
// non-nil, an empty map when the definition has no attach fields.
func (r *Resource) GetNode(name string) (*Node, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	raw, err := r.GetNodeJSON(name)
	if err != nil {
		return nil, err
	}

	var node Node
	if err := unmarshalJSON([]byte(raw), &node); err != nil {
		return nil, err
	}
	node.Name = name
	if node.Attach == nil {
		node.Attach = make(map[string]any)
	}
	return &node, nil
}

// Clear clears loaded content.
// This method fails if resources are currently loading.
func (r *Resource) Clear() error {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return useErr
	}
	defer done()

	if native.MaaResourceClear(r.handle) {
		return nil
	}
	return errors.New("failed to clear resource")
}

// status returns the loading status of a resource identified by id.
func (r *Resource) status(resId int64) Status {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return StatusInvalid
	}
	defer done()

	return Status(native.MaaResourceStatus(r.handle, resId))
}

func (r *Resource) wait(resId int64) Status {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return StatusInvalid
	}
	defer done()

	return Status(native.MaaResourceWait(r.handle, resId))
}

// Loaded reports the validity flag of the loaded resource content. A newly
// created resource reports true; submitting a load flips the flag to false
// until the load completes.
func (r *Resource) Loaded() bool {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return false
	}
	defer done()

	return native.MaaResourceLoaded(r.handle)
}

// GetLoadDetail returns diagnostics for a completed load. Pending, unknown
// and cleared resource IDs return an error.
func (r *Resource) GetLoadDetail(id int64) (*ResourceLoadingDetail, error) {
	_, done, err := r.state.begin()
	if err != nil {
		return nil, err
	}
	defer done()
	buf := buffer.NewStringBuffer()
	defer buf.Destroy()
	if !native.MaaResourceGetLoadDetail(r.handle, id, buf.Handle()) {
		return nil, fmt.Errorf("resource load detail unavailable for %d", id)
	}
	var detail ResourceLoadingDetail
	if err := unmarshalJSON([]byte(buf.Get()), &detail); err != nil {
		return nil, err
	}
	return &detail, nil
}

// WeChatOCRConfig configures local SDK/runtime discovery. Explicit paths must
// be absolute and RuntimeDir and OCRPath must be supplied together.
type WeChatOCRConfig struct {
	SDKPath            string   `json:"sdk_path,omitempty"`
	RuntimeDir         string   `json:"runtime_dir,omitempty"`
	OCRPath            string   `json:"ocr_path,omitempty"`
	WorkerPath         string   `json:"worker_path,omitempty"`
	TempDir            string   `json:"temp_dir,omitempty"`
	Protocol           *uint32  `json:"protocol,omitempty"`
	StartupTimeoutMS   *uint32  `json:"startup_timeout_ms,omitempty"`
	RequestTimeoutMS   *uint32  `json:"request_timeout_ms,omitempty"`
	MaxPendingRequests *uint32  `json:"max_pending_requests,omitempty"`
	SearchRoots        []string `json:"search_roots,omitempty"`
	ScanSystem         *bool    `json:"scan_system,omitempty"`
}

// ConfigureWeChatOCR configures a local resource before posting any loads.
// A zero config enables automatic discovery. Resource.Clear resets the config.
func (r *Resource) ConfigureWeChatOCR(config WeChatOCRConfig) error {
	data, err := marshalJSON(config)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("WeChatOCR configuration encoded to no bytes")
	}
	return r.setOption(native.MaaResOption_WeChatOCR, unsafe.Pointer(&data[0]), uintptr(len(data)))
}

// GetHash returns the hash of the loaded resource content.
// It fails while the hash is empty, for example on a newly created resource
// that has never posted a load.
func (r *Resource) GetHash() (string, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return "", useErr
	}
	defer done()

	hash := buffer.NewStringBuffer()
	defer hash.Destroy()

	got := native.MaaResourceGetHash(r.handle, hash.Handle())
	if !got {
		return "", errors.New("failed to get resource hash")
	}
	return hash.Get(), nil
}

// GetNodeList returns the node list of the resource.
func (r *Resource) GetNodeList() ([]string, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	nodeList := buffer.NewStringListBuffer()
	defer nodeList.Destroy()

	got := native.MaaResourceGetNodeList(r.handle, nodeList.Handle())
	if !got {
		return nil, errors.New("failed to get node list")
	}
	taskListArr := nodeList.GetAll()

	return taskListArr, nil
}

// GetCustomRecognitionList returns the custom recognition list of the resource.
func (r *Resource) GetCustomRecognitionList() ([]string, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	recognitionList := buffer.NewStringListBuffer()
	defer recognitionList.Destroy()

	got := native.MaaResourceGetCustomRecognitionList(r.handle, recognitionList.Handle())
	if !got {
		return nil, errors.New("failed to get custom recognition list")
	}

	return recognitionList.GetAll(), nil
}

// GetCustomActionList returns the custom action list of the resource.
func (r *Resource) GetCustomActionList() ([]string, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	actionList := buffer.NewStringListBuffer()
	defer actionList.Destroy()

	got := native.MaaResourceGetCustomActionList(r.handle, actionList.Handle())
	if !got {
		return nil, errors.New("failed to get custom action list")
	}

	return actionList.GetAll(), nil
}

// GetDefaultRecognitionParam returns the default recognition parameters for the specified type from DefaultPipelineMgr.
// recoType is a recognition type (e.g., RecognitionTypeOCR, RecognitionTypeTemplateMatch).
// Known types return typed parameters; other types supported by the native library
// return *RawRecognitionParam. Native lookup failures and known-type decode errors are returned.
func (r *Resource) GetDefaultRecognitionParam(recoType RecognitionType) (RecognitionParam, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	buf := buffer.NewStringBuffer()
	defer buf.Destroy()
	ok := native.MaaResourceGetDefaultRecognitionParam(r.handle, string(recoType), buf.Handle())
	if !ok {
		return nil, fmt.Errorf("failed to get default recognition param: %s", recoType)
	}

	jsonStr := buf.Get()
	if jsonStr == "" {
		return nil, errors.New("default recognition param is empty")
	}

	param, err := decodeRecognitionParam(recoType, []byte(jsonStr))
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal default recognition param: %w", err)
	}

	return param, nil
}

// GetDefaultActionParam returns the default action parameters for the specified type from DefaultPipelineMgr.
// actionType is an action type (e.g., ActionTypeClick, ActionTypeSwipe).
// Known types return typed parameters; other types supported by the native library
// return *RawActionParam. Native lookup failures and known-type decode errors are returned.
func (r *Resource) GetDefaultActionParam(actionType ActionType) (ActionParam, error) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return nil, useErr
	}
	defer done()

	buf := buffer.NewStringBuffer()
	defer buf.Destroy()
	ok := native.MaaResourceGetDefaultActionParam(r.handle, string(actionType), buf.Handle())
	if !ok {
		return nil, fmt.Errorf("failed to get default action param: %s", actionType)
	}

	jsonStr := buf.Get()
	if jsonStr == "" {
		return nil, errors.New("default action param is empty")
	}

	param, err := decodeActionParam(actionType, []byte(jsonStr))
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal default action param: %w", err)
	}

	return param, nil
}

// AddSink adds an event callback sink and returns the sink ID.
// The sink ID can be used to remove the sink later.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
// It returns 0 if registration fails or the object is closed.
func (r *Resource) AddSink(sink ResourceEventSink) int64 {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return 0
	}
	defer done()
	if r.state.external {
		return 0
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	id := registerEventCallback(sink, r.state)
	sinkId := native.MaaResourceAddSink(
		r.handle,
		_MaaEventCallbackAgent,
		uintptr(id),
	)

	if sinkId == 0 {
		unregisterEventCallback(id)
		return 0
	}

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		v.SinkIDToEventCallbackID[sinkId] = id
	})

	return sinkId
}

// RemoveSink removes an event callback sink by sink ID. Removing an unknown
// or already-removed sink ID is a no-op.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) RemoveSink(sinkId int64) {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return
	}
	defer done()
	if r.state.external {
		return
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		unregisterEventCallback(v.SinkIDToEventCallbackID[sinkId])
		delete(v.SinkIDToEventCallbackID, sinkId)
	})

	native.MaaResourceRemoveSink(r.handle, sinkId)
}

// ClearSinks clears all event callback sinks.
// The instance and associated taskers must be idle: stop new submissions and
// let their work and callbacks finish. Do not call this from a callback.
func (r *Resource) ClearSinks() {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return
	}
	defer done()
	if r.state.external {
		return
	}
	r.state.registrationMu.Lock()
	defer r.state.registrationMu.Unlock()

	store.ResStore.Update(r.handle, func(v *store.ResStoreValue) {
		for _, id := range v.SinkIDToEventCallbackID {
			unregisterEventCallback(id)
		}
		v.SinkIDToEventCallbackID = make(map[int64]uint64)
	})

	native.MaaResourceClearSinks(r.handle)
}

// ResourceEventSink is the interface for receiving resource-level events.
// Handler methods run synchronously on native calling threads, may overlap
// with other callbacks, and must not wait for work that requires them to
// return.
type ResourceEventSink interface {
	// OnResourceLoading receives Resource.Loading events: status is
	// EventStatusStarting before the load runs, then EventStatusSucceeded or
	// EventStatusFailed with the outcome, and detail describes the submitted
	// path.
	OnResourceLoading(res *Resource, event EventStatus, detail ResourceLoadingDetail)
}

// resourceEventSinkAdapter is a lightweight adapter that makes it easy to register
// a single-event handler via a callback function.
type resourceEventSinkAdapter struct {
	onResourceLoading func(EventStatus, ResourceLoadingDetail)
}

// OnResourceLoading implements ResourceEventSink by forwarding
// Resource.Loading events to the registered callback, if any.
func (a *resourceEventSinkAdapter) OnResourceLoading(res *Resource, status EventStatus, detail ResourceLoadingDetail) {
	if a == nil || a.onResourceLoading == nil {
		return
	}
	a.onResourceLoading(status, detail)
}

// OnResourceLoading registers a callback sink that only handles Resource.Loading events and returns the sink ID.
// The sink ID can be used to remove the sink later.
func (r *Resource) OnResourceLoading(fn func(EventStatus, ResourceLoadingDetail)) int64 {
	_, done, useErr := r.state.begin()
	if useErr != nil {
		return 0
	}
	defer done()

	sink := &resourceEventSinkAdapter{onResourceLoading: fn}
	return r.AddSink(sink)
}
