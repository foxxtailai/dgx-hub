package api

import (
	"context"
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
