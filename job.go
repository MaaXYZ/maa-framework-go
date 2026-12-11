package maa

import (
	"errors"
	"sync"
	"sync/atomic"
)

// Job represents an asynchronous job with status tracking capabilities.
// It provides methods to check the job status and wait for completion.
// Wait, status queries and predicates, and Error may be called concurrently.
// Multiple waiters share the completed result, and status queries remain
// available while a wait is in progress. A Job must not be copied.
type Job struct {
	id          int64
	finalStatus atomic.Int32
	waitMu      sync.Mutex
	statusFunc  func(id int64) Status
	waitFunc    func(id int64) Status
	err         error
	owner       *handleState
}

func newJob(id int64, statusFunc func(id int64) Status, waitFunc func(id int64) Status, owner ...*handleState) *Job {
	job := &Job{
		id:         id,
		statusFunc: statusFunc,
		waitFunc:   waitFunc,
	}
	if len(owner) != 0 {
		job.owner = owner[0]
		job.owner.trackJob(id)
	}
	return job
}

func newFailedJob(err error) *Job {
	job := &Job{err: err}
	job.finalStatus.Store(int32(StatusFailure))
	return job
}

// failJob pairs a terminal-failed job with its submission error so callers
// that check the error and callers that ignore it observe the same failure.
// The failed job has no native id; its status is fixed at StatusFailure.
func failJob(err error) (*Job, error) {
	return newFailedJob(err), err
}

// ID returns the native job ID, or zero if submission failed. For a resource
// load, pass this ID to Resource.GetLoadDetail after completion.
func (j *Job) ID() int64 { return j.id }

// Error reports why the job could not be submitted or used.
func (j *Job) Error() error {
	if j.err != nil {
		return j.err
	}
	if j.owner != nil {
		return j.owner.check()
	}
	return nil
}

// Status returns the current status of the job. It reports StatusFailure when
// the job carries an error and no terminal status has been cached yet, for
// example after a failed submission or after the owning handle has been
// closed.
func (j *Job) Status() Status {
	if status := Status(j.finalStatus.Load()); !status.Invalid() {
		return status
	}
	if j.Error() != nil {
		return StatusFailure
	}
	return j.trackStatus(j.statusFunc(j.id))
}

func (j *Job) trackStatus(status Status) Status {
	if j.owner != nil && status.Done() {
		j.owner.untrackJob(j.id)
	}
	return status
}

// Invalid reports whether the status is invalid.
func (j *Job) Invalid() bool {
	return j.Status().Invalid()
}

// Pending reports whether the status is pending.
func (j *Job) Pending() bool {
	return j.Status().Pending()
}

// Running reports whether the status is running.
func (j *Job) Running() bool {
	return j.Status().Running()
}

// Success reports whether the status is success.
func (j *Job) Success() bool {
	return j.Status().Success()
}

// Failure reports whether the status is a failure.
func (j *Job) Failure() bool {
	return j.Status().Failure()
}

// Cancelled reports whether an external stop cancelled this job.
func (j *Job) Cancelled() bool { return j.Status().Cancelled() }

// Done reports whether the job has reached a terminal status.
func (j *Job) Done() bool {
	return j.Status().Done()
}

// Wait blocks until the job completes and returns the job instance. It
// returns immediately without waiting for native work when the job carries
// an error, such as a failed submission or a closed owning handle. The
// terminal status reported by Wait is cached: later Status calls return it
// instead of querying the native layer again.
func (j *Job) Wait() *Job {
	j.waitMu.Lock()
	defer j.waitMu.Unlock()
	if j.Error() != nil {
		return j
	}
	if Status(j.finalStatus.Load()).Invalid() {
		j.finalStatus.Store(int32(j.trackStatus(j.waitFunc(j.id))))
	}
	return j
}

func newFailedTaskJob(err error) *TaskJob {
	return newTaskJob(0, nil, nil, nil, nil, err)
}

// failTaskJob pairs a terminal-failed task job with its submission error so
// callers that check the error and callers that ignore it observe the same
// failure. The failed task job has no native id; its status is fixed at
// StatusFailure.
func failTaskJob(err error) (*TaskJob, error) {
	return newFailedTaskJob(err), err
}

// TaskJob extends Job with task-specific functionality.
// It provides additional methods to retrieve task details.
// Wait, status queries and predicates, and Error may be called concurrently.
// Multiple waiters share the completed result, and status queries remain
// available while a wait is in progress. A TaskJob must not be copied.
type TaskJob struct {
	job                  *Job
	getTaskDetailFunc    func(id int64) (*TaskDetail, error)
	overridePipelineFunc func(id int64, override any) error
	err                  error
}

func newTaskJob(
	id int64,
	statusFunc func(id int64) Status,
	waitFunc func(id int64) Status,
	getTaskDetailFunc func(id int64) (*TaskDetail, error),
	overridePipelineFunc func(id int64, override any) error,
	err error,
	owner ...*handleState,
) *TaskJob {
	job := newJob(id, statusFunc, waitFunc, owner...)
	return &TaskJob{
		job:                  job,
		getTaskDetailFunc:    getTaskDetailFunc,
		overridePipelineFunc: overridePipelineFunc,
		err:                  err,
	}
}

// ID returns the native task ID, or zero if submission failed. Pass this ID to
// Tasker.GetTaskDetail or TaskJob.GetDetail to query the task afterwards.
func (j *TaskJob) ID() int64 { return j.job.id }

// Status returns the current status of the task job.
// If the task job has an error, it returns StatusFailure.
func (j *TaskJob) Status() Status {
	if j.err != nil {
		return StatusFailure
	}
	return j.job.Status()
}

// Wait blocks until the task job completes and returns the TaskJob instance.
func (j *TaskJob) Wait() *TaskJob {
	if j.Error() == nil {
		j.job.Wait()
	}
	return j
}

// Error returns the error of the task job.
func (j *TaskJob) Error() error {
	if j.err != nil {
		return j.err
	}
	return j.job.Error()
}

// Invalid reports whether the status is invalid.
func (j *TaskJob) Invalid() bool {
	return j.Status().Invalid()
}

// Pending reports whether the status is pending.
func (j *TaskJob) Pending() bool {
	return j.Status().Pending()
}

// Running reports whether the status is running.
func (j *TaskJob) Running() bool {
	return j.Status().Running()
}

// Success reports whether the status is success.
func (j *TaskJob) Success() bool {
	return j.Status().Success()
}

// Failure reports whether the status is a failure.
func (j *TaskJob) Failure() bool {
	return j.Status().Failure()
}

// Cancelled reports whether an external stop cancelled this job.
func (j *TaskJob) Cancelled() bool { return j.Status().Cancelled() }

// Done reports whether the job has reached a terminal status.
func (j *TaskJob) Done() bool {
	return j.Status().Done()
}

// GetDetail retrieves the detailed information of the task.
func (j *TaskJob) GetDetail() (*TaskDetail, error) {
	if err := j.Error(); err != nil {
		return nil, err
	}
	if j.getTaskDetailFunc == nil {
		return nil, errors.New("getTaskDetailFunc is nil")
	}
	return j.getTaskDetailFunc(j.job.id)
}

// OverridePipeline overrides the pipeline of a queued or running task; it
// fails once the task has completed. The override parameter can be a JSON
// string, []byte, or any JSON-marshalable value; nil marshals to an empty
// override object, which the native layer treats as a no-op success.
func (j *TaskJob) OverridePipeline(override any) error {
	if err := j.Error(); err != nil {
		return err
	}
	if j.overridePipelineFunc == nil {
		return errors.New("overridePipelineFunc is nil")
	}
	return j.overridePipelineFunc(j.job.id, override)
}
