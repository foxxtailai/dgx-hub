package api

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"dgx-hub/internal/model"
)

// configMu protects worker membership. Each worker publishes only to its own
// entry, so a late SSH result cannot overwrite a replacement check's status.
type activityCheck struct {
	nodeID string
	cancel context.CancelFunc
	status atomic.Value
}

func (s *Server) stopCheck(id string) {
	if check := s.checks[id]; check != nil {
		check.cancel()
		delete(s.checks, id)
	}
}

func (s *Server) stopNodeChecks(nodeID string) {
	for id, check := range s.checks {
		if check.nodeID == nodeID {
			s.stopCheck(id)
		}
	}
}

func (s *Server) startCheck(node model.Node, service model.Service) {
	s.stopCheck(service.ID)
	settings := service.Settings
	if s.workerContext == nil || settings.CheckCommand == "" || settings.IntervalSeconds < 1 {
		return
	}
	ctx, cancel := context.WithCancel(s.workerContext)
	check := &activityCheck{nodeID: node.ID, cancel: cancel}
	check.status.Store("pending")
	s.checks[service.ID] = check
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		for ctx.Err() == nil {
			select {
			case s.probeSlots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			probeCtx, finish := context.WithTimeout(ctx, 15*time.Second)
			code, err := s.probe(probeCtx, node.SSHTarget, settings.CheckCommand, io.Discard, io.Discard)
			status := "unknown"
			if probeCtx.Err() == nil && code != nil && *code >= 0 && *code != 255 {
				if *code == 0 && err == nil {
					status = "active"
				} else if *code != 0 {
					status = "inactive"
				}
			}
			finish()
			<-s.probeSlots
			check.status.Store(status)
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(settings.IntervalSeconds) * time.Second):
			}
		}
	}()
}

func (s *Server) serviceActivity(w http.ResponseWriter, r *http.Request) {
	s.configMu.RLock()
	defer s.configMu.RUnlock()
	result := make(map[string]string, len(s.checks))
	for id, check := range s.checks {
		result[id] = check.status.Load().(string)
	}
	jsonResponse(w, 200, result)
}
