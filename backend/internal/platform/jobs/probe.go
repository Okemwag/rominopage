package jobs

import (
	"context"
	"log/slog"

	"github.com/riverqueue/river"
)

// ProbeArgs exercises the durable job infrastructure without touching tenant data.
type ProbeArgs struct {
	Reference string `json:"reference"`
}

func (ProbeArgs) Kind() string { return "platform_probe" }

type ProbeWorker struct {
	river.WorkerDefaults[ProbeArgs]
	Log *slog.Logger
}

func (w *ProbeWorker) Work(ctx context.Context, job *river.Job[ProbeArgs]) error {
	w.Log.InfoContext(ctx, "platform probe completed", "job_id", job.ID, "reference", job.Args.Reference)
	return nil
}
