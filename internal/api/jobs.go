package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/jobs"
)

// Job is a piece of background work: an import, or analysing episodes.
type Job struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind" enum:"anime.import,manga.import,manga.view,media.analyze,resource.import"`
	Subject    string     `json:"subject" doc:"What it works on, such as a work's name; may be empty"`
	Status     string     `json:"status" enum:"queued,running,done,failed"`
	DoneUnits  int        `json:"doneUnits"`
	TotalUnits int        `json:"totalUnits"`
	Error      *Failure   `json:"error,omitempty" doc:"Why the job failed"`
	CreatedAt  time.Time  `json:"createdAt"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

type jobOutput struct {
	Body Job
}

type jobsOutput struct {
	Body struct {
		Jobs       []Job `json:"jobs" doc:"Newest first: all that are running or failed, the next queued and the latest finished"`
		MoreQueued int   `json:"moreQueued" doc:"Queued jobs left out of the list"`
	}
}

func toJob(j *jobs.Job) Job {
	return Job{ID: j.ID, Kind: j.Kind, Subject: j.Subject, Status: j.Status, DoneUnits: j.DoneUnits,
		TotalUnits: j.TotalUnits, Error: failure(j.Error), CreatedAt: j.CreatedAt, StartedAt: j.StartedAt,
		FinishedAt: j.FinishedAt}
}

// How many queued and finished jobs the list shows.
const (
	queuedShown   = 50
	finishedShown = 30
)

func (s *server) registerJobs() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "listJobs",
		Method:      http.MethodGet,
		Path:        "/admin/jobs",
		Summary:     "Background jobs: queued, running, failed and the latest finished",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*jobsOutput, error) {
		list, more, err := s.deps.Jobs.List(ctx, queuedShown, finishedShown)
		if err != nil {
			return nil, toHTTP(err)
		}
		out := &jobsOutput{}
		out.Body.MoreQueued = more
		out.Body.Jobs = make([]Job, 0, len(list))
		for _, j := range list {
			out.Body.Jobs = append(out.Body.Jobs, toJob(j))
		}
		return out, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "getJob",
		Method:      http.MethodGet,
		Path:        "/admin/jobs/{id}",
		Summary:     "A background job's progress",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *idInput) (*jobOutput, error) {
		j, err := s.deps.Jobs.Get(ctx, in.ID)
		if err != nil {
			return nil, toHTTP(err)
		}
		return &jobOutput{Body: toJob(j)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "retryJob",
		Method:        http.MethodPost,
		Path:          "/admin/jobs/{id}/retry",
		Summary:       "Queue a failed job again",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Jobs.Retry(ctx, in.ID))
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "dismissJob",
		Method:        http.MethodDelete,
		Path:          "/admin/jobs/{id}",
		Summary:       "Forget a failed job",
		Tags:          tags,
		Middlewares:   admin,
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *idInput) (*struct{}, error) {
		return nil, toHTTP(s.deps.Jobs.Dismiss(ctx, in.ID))
	})
}
