package api

import (
	"context"
	"log"

	"dgx-hub/internal/model"
)

// The caller holds configMu so edits can cancel each worker before closing
// its tunnel and starting a worker with the updated settings.
func (s *Server) startAutoTunnels(nodeID string) {
	if s.autoTunnelContext == nil || s.autoTunnelContext.Err() != nil {
		return
	}
	services, err := s.store.Services()
	if err != nil {
		log.Printf("load services for auto-start tunnels: %v", err)
		return
	}
	for _, service := range services {
		if !service.AutoStartTunnel || (nodeID != "" && service.NodeID != nodeID) {
			continue
		}
		node, err := s.store.Node(service.NodeID)
		if err != nil {
			log.Printf("load node for auto-start tunnel for service %q: %v", service.Name, err)
			continue
		}
		s.startAutoTunnel(node, service)
	}
}

func (s *Server) startAutoTunnel(node model.Node, service model.Service) {
	if !service.AutoStartTunnel || s.autoTunnelContext == nil || s.autoTunnelContext.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(s.autoTunnelContext)
	finish := s.trackTunnelLaunch(node.ID, service.ID, cancel)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer finish()
		s.tunnels.Maintain(ctx, node, service)
	}()
}
