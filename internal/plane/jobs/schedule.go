package jobs

import (
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// TickOpts inserts a periodic job unless one is still waiting or running. River
// counts finished jobs too by default, which would let it run once a day.
func TickOpts(queue string) *river.InsertOpts {
	return &river.InsertOpts{
		Queue:       queue,
		MaxAttempts: 1, // the next tick is the retry
		UniqueOpts: river.UniqueOpts{
			ByArgs: true,
			// Part of the unique key, so that finished jobs inserted with the
			// former options no longer block.
			ByQueue: true,
			ByState: []rivertype.JobState{
				rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRetryable,
				rivertype.JobStateRunning, rivertype.JobStateScheduled,
			},
		},
	}
}
