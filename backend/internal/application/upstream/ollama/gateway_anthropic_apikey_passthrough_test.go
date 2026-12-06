package ollama

import (
	"sync"
)

type gatewayActivityScheduleRecorder struct {
	ids       []int64
	scheduled sync.Map
}

func (r *gatewayActivityScheduleRecorder) ScheduleLastUsedUpdate(id int64) {
	r.ids = append(r.ids, id)
	r.scheduled.Store(id, struct{}{})
}
