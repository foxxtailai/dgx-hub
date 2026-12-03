package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"dgx-hub/internal/model"
)

func savedService(t *testing.T, s *Server, n model.Node, settings model.ServiceSettings) model.Service {
	t.Helper()
	service := model.Service{Name: "Notebook", NodeID: n.ID, RemoteHost: "127.0.0.1", RemotePort: 8080, Settings: settings}
	body, err := json.Marshal(service)
	if err != nil {
		t.Fatal(err)
	}
	w := request(s, "POST", "/api/services", string(body), true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &service); err != nil {
		t.Fatal(err)
	}
	return service
}

func TestServiceActionsAreScopedAndConfirmed(t *testing.T) {
	s, node, executor := actionSetup(t, false)
	button := model.ActionButton{Color: "#ccddee", ConfirmBeforeRun: true}
	service := savedService(t, s, node, model.ServiceSettings{
		Open: button, Actions: []model.ServiceAction{{ActionButton: button, ID: "restart", Name: "Restart", Steps: []model.ActionStep{{Command: "first"}, {Command: "second"}}}},
	})
	other := savedService(t, s, node, model.ServiceSettings{})
	path := "/api/services/" + service.ID
	if w := request(s, "PATCH", path, `{"name":"Hub"}`, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(s, "GET", "/services/"+service.ID+"/open?token="+s.launch, "", false); w.Code != 409 {
		t.Fatal(w.Code)
	}
	for _, tc := range []struct {
		path, body string
		want       int
	}{
		{"/api/services/" + other.ID + "/actions/restart/runs", `{"confirmed":true}`, 404},
		{path + "/actions/restart/runs", `{"confirmed":false}`, 409},
		{"/api/nodes/" + node.ID + "/actions/restart/runs", `{"confirmed":true}`, 404},
	} {
		if w := request(s, "POST", tc.path, tc.body, true); w.Code != tc.want {
			t.Fatal(tc.path, w.Code, w.Body.String())
		}
	}
	if executor.calls.Load() != 0 {
		t.Fatal("saving or rejecting a launch executed a command")
	}
	w := request(s, "POST", path+"/actions/restart/runs", `{"confirmed":true}`, true)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	var run model.ActionRun
	if err := json.Unmarshal(w.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	run = waitAPIRun(t, s, run.ID)
	if run.Status != "success" || run.NodeID != node.ID || run.ActionID != "service:"+service.ID+":restart" || len(run.Steps) != 2 || run.Steps[1].Command != "second" {
		t.Fatal(run)
	}
	if w := request(s, "PATCH", path, `{"settings":{"actions":[{"id":"new","name":"Missing steps"}]}}`, true); w.Code != 400 {
		t.Fatal(w.Code)
	}
	catalogue, err := s.store.Actions()
	if err != nil || len(catalogue) != 0 {
		t.Fatal(catalogue, err)
	}
}

func TestActivityFollowsSavedCommandAndInterval(t *testing.T) {
	s, node, _ := actionSetup(t, false)
	service := savedService(t, s, node, model.ServiceSettings{CheckCommand: "probe", IntervalSeconds: 1})
	blocked, stopped := make(chan struct{}), make(chan struct{})
	calls := 0
	s.probe = func(ctx context.Context, target, command string, _, _ io.Writer) (*int, error) {
		if target != node.SSHTarget {
			t.Errorf("unexpected check target %q", target)
		}
		code := 0
		switch command {
		case "probe":
			calls++
			if calls > 1 {
				code = 3
				return &code, errors.New("inactive")
			}
		case "unreachable":
			code = 255
			return &code, errors.New("SSH failure")
		case "blocked":
			close(blocked)
			<-ctx.Done()
			close(stopped)
			return nil, ctx.Err()
		default:
			t.Errorf("unexpected check %q", command)
		}
		return &code, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	defer func() { cancel(); s.Wait() }()
	want := func(state string) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for time.Now().Before(until) {
			w := request(s, "GET", "/api/service-activity", "", false)
			var states map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &states); err != nil {
				t.Fatal(err)
			}
			if states[service.ID] == state {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("activity never reached %q", state)
	}
	patch := func(body string) {
		t.Helper()
		if w := request(s, "PATCH", "/api/services/"+service.ID, body, true); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	want("active")
	want("inactive")
	patch(`{"settings":{"check_command":"unreachable","interval_seconds":60}}`)
	want("unknown")
	patch(`{"settings":{"check_command":"blocked","interval_seconds":60}}`)
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("replacement never started")
	}
	patch(`{"settings":{"check_command":""}}`)
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("disabled probe still running")
	}
	want("")
}
