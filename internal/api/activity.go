package api

import (
	"context"
	"io"
	"net/http"
	"time"

	"dgx-hub/internal/model"
)

// configMu protects worker membership and status. Each worker publishes only to its own
// entry, so a late SSH result cannot overwrite a replacement check's status.
type activityCheck struct {
	nodeID      string
	cancel      context.CancelFunc
	status      string
	wake        chan struct{}
	cancelProbe context.CancelFunc
}

// Wake the current probe worker and discard any reading that started before the action finished.
func (s *Server) recheckService(serviceID, nodeID string) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	check := s.checks[serviceID]
	if check == nil || check.nodeID != nodeID {
		return
	}
	check.status = "pending"
	if check.cancelProbe != nil {
		check.cancelProbe()
	}
	select {
	case check.wake <- struct{}{}:
	default:
	}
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
	check := &activityCheck{nodeID: node.ID, cancel: cancel, status: "pending", wake: make(chan struct{}, 1)}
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
			s.configMu.Lock()
			// A recheck queued while waiting for a slot is covered by this probe.
			select {
			case <-check.wake:
			default:
			}
			probeCtx, finish := context.WithTimeout(ctx, 15*time.Second)
			check.cancelProbe = finish
			s.configMu.Unlock()
			status := "unknown"
			if probeCtx.Err() == nil {
				code, err := s.probe(probeCtx, node.SSHTarget, settings.CheckCommand, io.Discard, io.Discard)
				if probeCtx.Err() == nil && code != nil && *code >= 0 && *code != 255 {
					if *code == 0 && err == nil {
						status = "active"
					} else if *code != 0 {
						status = "inactive"
					}
				}
			}
			finish()
			<-s.probeSlots
			s.configMu.Lock()
			// If a command finished during this probe, keep the indicator pending
			// until the probe that starts after the command has its result.
			check.cancelProbe = nil
			if len(check.wake) == 0 {
				check.status = status
			}
			s.configMu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-check.wake:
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
		result[id] = check.status
	}
	jsonResponse(w, 200, result)
}
