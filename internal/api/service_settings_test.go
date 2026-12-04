package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dgx-hub/internal/actions"
	"dgx-hub/internal/model"
	"dgx-hub/internal/storage"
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
	if w := request(s, "GET", "/services/"+service.ID+"/open?token="+s.launch+"&confirmed=1", "", false); w.Code != 303 || w.Header().Get("Location") != "http://127.0.0.1:45678/" {
		t.Fatal(w.Code, w.Body.String())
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

func TestLegacyServicePatchKeepsOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE nodes (id TEXT PRIMARY KEY, name TEXT, ssh_target TEXT, data_path TEXT);
		INSERT INTO nodes VALUES ('station','Station','station','');
		CREATE TABLE services (id TEXT PRIMARY KEY, name TEXT, node_id TEXT REFERENCES nodes(id), remote_host TEXT, remote_port INTEGER, scheme TEXT, path TEXT);
		INSERT INTO services VALUES ('old','Notebook','station','localhost',8000,'http','/');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := New(store, fakeMetrics{}, &fakeTunnels{}, "127.0.0.1:8787", nil, "test")
	defer s.Close()
	w := request(s, "PATCH", "/api/services/old", `{"name":"Renamed"}`, true)
	got, err := store.Service("old")
	if w.Code != 200 || err != nil || got.Name != "Renamed" || got.Settings.IntervalSeconds != 30 || got.Settings.Open.Hidden {
		t.Fatal(w.Code, got, err)
	}
	if w := request(s, "GET", "/services/old/open?token="+s.launch, "", false); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestServiceBodyLimit(t *testing.T) {
	s, _ := setup(t)
	for _, body := range []string{`{"name":"` + strings.Repeat("a", 2<<20) + `"}`, "{}" + strings.Repeat(" ", 2<<20)} {
		w := request(s, "POST", "/api/services", body, true)
		if w.Code != 413 || !strings.Contains(w.Body.String(), "2048 KiB") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

type gatedServiceAction struct {
	started chan struct{}
	finish  chan struct{}
}

func (gate gatedServiceAction) Execute(ctx context.Context, _ model.Node, _ model.ActionStep, _, _ io.Writer) (*int, error) {
	close(gate.started)
	select {
	case <-gate.finish:
		code := 0
		return &code, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestServiceActionCompletionRefreshesOnlyItsProbe(t *testing.T) {
	s, node, _ := actionSetup(t, false)
	s.actions.Close()
	gate := gatedServiceAction{started: make(chan struct{}), finish: make(chan struct{})}
	s.actions = actions.New(s.store, gate)
	service := savedService(t, s, node, model.ServiceSettings{
		CheckCommand: "service", IntervalSeconds: 3600,
		Actions: []model.ServiceAction{{ID: "stop", Name: "Stop", Steps: []model.ActionStep{{Command: "stop"}}}},
	})
	other := savedService(t, s, node, model.ServiceSettings{CheckCommand: "other", IntervalSeconds: 3600})
	first, refreshed, otherProbes := make(chan struct{}), make(chan struct{}), make(chan struct{}, 2)
	s.probe = func(ctx context.Context, _, command string, _, _ io.Writer) (*int, error) {
		code := 0
		if command == "other" {
			otherProbes <- struct{}{}
			return &code, nil
		}
		select {
		case <-first:
			close(refreshed)
			code = 3
			return &code, errors.New("inactive")
		default:
			close(first)
			<-ctx.Done()
			return &code, nil // A stale result from the superseded probe.
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	s.Start(ctx)
	defer func() { cancel(); s.Wait() }()
	wait := func(ready <-chan struct{}) {
		t.Helper()
		select {
		case <-ready:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for command")
		}
	}
	wait(first)
	wait(otherProbes)
	w := request(s, "POST", "/api/services/"+service.ID+"/actions/stop/runs", `{}`, true)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	wait(gate.started)
	select {
	case <-refreshed:
		t.Fatal("refreshed during the action")
	default:
	}
	close(gate.finish)
	wait(refreshed)
	deadline := time.Now().Add(3 * time.Second)
	for {
		w := request(s, "GET", "/api/service-activity", "", false)
		var statuses map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &statuses); err != nil {
			t.Fatal(err)
		}
		if statuses[service.ID] == "inactive" && statuses[other.ID] == "active" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(statuses)
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case <-otherProbes:
		t.Fatal("another service was rechecked")
	default:
	}
}
