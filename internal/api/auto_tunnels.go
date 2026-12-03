package api

import (
	"context"
	"log"

	"dgx-hub/internal/model"
)

type serviceTunnelConfig struct {
	node, host, scheme, path string
	port, localPort          int
	auto                     bool
}

func tunnelConfig(v model.Service) serviceTunnelConfig {
	cfg := serviceTunnelConfig{node: v.NodeID, host: v.RemoteHost, scheme: v.Scheme, path: v.Path, port: v.RemotePort, auto: v.AutoStartTunnel}
	if v.FixedLocalPort != nil {
		cfg.localPort = *v.FixedLocalPort
	}
	return cfg
}

// The caller holds configMu so edits can cancel each worker before closing
// its tunnel and starting a worker with the updated settings.
func (s *Server) startNodeServices(nodeID string) {
	if s.workerContext == nil || s.workerContext.Err() != nil {
		return
	}
	services, err := s.store.Services()
	if err != nil {
		log.Printf("load services for background workers: %v", err)
		return
	}
	for _, service := range services {
		if nodeID != "" && service.NodeID != nodeID {
			continue
		}
		node, err := s.store.Node(service.NodeID)
		if err != nil {
			log.Printf("load node for service %q: %v", service.Name, err)
			continue
		}
		s.startAutoTunnel(node, service)
		s.startCheck(node, service)
	}
}

func (s *Server) startAutoTunnel(node model.Node, service model.Service) {
	if !service.AutoStartTunnel || s.workerContext == nil || s.workerContext.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(s.workerContext)
	finish := s.trackTunnelLaunch(node.ID, service.ID, cancel)
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer finish()
		s.tunnels.Maintain(ctx, node, service)
	}()
}
