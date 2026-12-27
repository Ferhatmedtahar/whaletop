package app

import (
	"context"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
)

// Source is where Whaletop gets its Docker data from: the real engine or the demo.
type Source interface {
	Snapshot(ctx context.Context) (docker.Snapshot, error)
	Events(ctx context.Context) <-chan docker.Event
	Stats(ctx context.Context, id string) (docker.Usage, error)
	Logs(ctx context.Context, id string, tail int) ([]string, error)
	Do(ctx context.Context, action, id string) error
	Compose(ctx context.Context, p docker.Project, action string) error
	Inspect(ctx context.Context, id string) (docker.Details, error)
	Remove(ctx context.Context, kind, id string) error
	Prune(ctx context.Context, kind string) (docker.PruneResult, error)
	DiskUsage(ctx context.Context) (docker.Disk, error)
}
