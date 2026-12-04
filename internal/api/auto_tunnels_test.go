package api

import (
	"context"
	"io"
	"testing"
	"time"

	"dgx-hub/internal/model"
)

func TestAutoStartTunnelFollowsSavedSettings(t *testing.T) {
	s, tm := setup(t)
	node, err := s.store.SaveNode(model.Node{Name: "Node", SSHTarget: "node"}, true)
	if err != nil {
		t.Fatal(err)
	}
	service := model.Service{Name: "Web", NodeID: node.ID, RemoteHost: "127.0.0.1", RemotePort: 8080, Scheme: "http", Path: "/"}
	if _, err = s.store.SaveService(service, true); err != nil {
		t.Fatal(err)
	}
	service.Settings = model.ServiceSettings{CheckCommand: "check", IntervalSeconds: 60}
	s.probe = func(ctx context.Context, _ string, _ string, _, _ io.Writer) (*int, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	port := 18080
	service.FixedLocalPort, service.AutoStartTunnel = &port, true
	service, err = s.store.SaveService(service, true)
	if err != nil {
		t.Fatal(err)
	}
	started, stopped := make(chan model.Service, 5), make(chan model.Service, 5)
	tm.maintain = func(ctx context.Context, _ model.Node, v model.Service) {
		started <- v
		<-ctx.Done()
		stopped <- v
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	t.Cleanup(func() { cancel(); s.Wait() })
	waitFor := func(ch <-chan model.Service, wantPort *int) {
		t.Helper()
		select {
		case got := <-ch:
			if got.ID != service.ID || (got.FixedLocalPort == nil) != (wantPort == nil) ||
				(wantPort != nil && *got.FixedLocalPort != *wantPort) || !got.AutoStartTunnel {
				t.Fatalf("unexpected auto-start service: %+v", got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("auto-start worker did not change state")
		}
	}
	waitFor(started, &port)

	path := "/api/services/" + service.ID
	check := s.checks[service.ID]
	w := request(s, "PATCH", path, `{"settings":{"check_command":"check","interval_seconds":60,"actions":[{"id":"new","name":"New","steps":[{"command":"date"}]}]}}`, true)
	if w.Code != 200 || check == nil || s.checks[service.ID] != check || tm.closedService != "" {
		t.Fatal("action-only edit interrupted a worker", w.Code, w.Body.String())
	}
	if w := request(s, "PATCH", path, `{"fixed_local_port":0}`, true); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(s, "PATCH", path, `{"fixed_local_port":null}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	waitFor(stopped, &port)
	waitFor(started, nil)
	if w := request(s, "PATCH", path, `{"auto_start_tunnel":false}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	waitFor(stopped, nil)
	cancel()
	s.Wait()
	if len(started) != 0 || tm.closedService != service.ID || tm.ensures != 0 {
		t.Fatal("unexpected tunnel startup or missing cleanup")
	}
}
