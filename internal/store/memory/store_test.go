// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package memory_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/google/ax/internal/store"
	"github.com/google/ax/internal/store/memory"
	"github.com/google/ax/pkg/apis/v1alpha1"
)

func TestListPagination(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()
	for _, name := range []string{"c", "a", "b"} {
		if err := s.SaveWorkspace(ctx, &v1alpha1.Workspace{
			Metadata: &v1alpha1.ObjectMeta{Name: "ws-" + name, Atespace: "default"},
		}); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveTask(ctx, &v1alpha1.Task{
			Metadata: &v1alpha1.ObjectMeta{Name: "task-" + name, Atespace: "default"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	wsNames := func(items []*v1alpha1.Workspace) []string {
		var out []string
		for _, ws := range items {
			out = append(out, ws.GetMetadata().GetName())
		}
		return out
	}
	taskNames := func(items []*v1alpha1.Task) []string {
		var out []string
		for _, task := range items {
			out = append(out, task.GetMetadata().GetName())
		}
		return out
	}

	page, err := s.ListWorkspaces(ctx, "default", 1, 1)
	if err != nil || !slices.Equal(wsNames(page), []string{"ws-a"}) {
		t.Fatalf("ListWorkspaces(limit=1, offset=1) = %v, %v; want [ws-a]", wsNames(page), err)
	}

	// Negative offset clamps to 0 and limit <= 0 applies default page limit.
	allWS, err := s.ListWorkspaces(ctx, "default", 0, -5)
	if err != nil || !slices.Equal(wsNames(allWS), []string{"ws-b", "ws-a", "ws-c"}) {
		t.Fatalf("ListWorkspaces(limit=0, offset=-5) = %v, %v; want [ws-b ws-a ws-c]", wsNames(allWS), err)
	}
	allTasks, err := s.ListTasks(ctx, "default", 0, -1)
	if err != nil || !slices.Equal(taskNames(allTasks), []string{"task-b", "task-a", "task-c"}) {
		t.Fatalf("ListTasks(limit=0, offset=-1) = %v, %v; want [task-b task-a task-c]", taskNames(allTasks), err)
	}

	empty, err := s.ListWorkspaces(ctx, "default", 10, 99)
	if err != nil || len(empty) != 0 {
		t.Fatalf("ListWorkspaces(offset=99) = %v, %v; want empty", wsNames(empty), err)
	}

	// Large limit + positive offset must not overflow int64 and panic.
	maxWS, err := s.ListWorkspaces(ctx, "default", math.MaxInt64, 1)
	if err != nil || !slices.Equal(wsNames(maxWS), []string{"ws-a", "ws-c"}) {
		t.Fatalf("ListWorkspaces(limit=MaxInt64, offset=1) = %v, %v; want [ws-a ws-c]", wsNames(maxWS), err)
	}
	maxTasks, err := s.ListTasks(ctx, "default", math.MaxInt64, 1)
	if err != nil || !slices.Equal(taskNames(maxTasks), []string{"task-a", "task-c"}) {
		t.Fatalf("ListTasks(limit=MaxInt64, offset=1) = %v, %v; want [task-a task-c]", taskNames(maxTasks), err)
	}
}

func TestUpdateWorkspaceStatus(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()

	if err := s.UpdateWorkspaceStatus(ctx, "default", "missing", &v1alpha1.WorkspaceStatus{Phase: v1alpha1.WorkspacePhaseReady}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateWorkspaceStatus(missing) = %v, want ErrNotFound", err)
	}

	if err := s.SaveWorkspace(ctx, &v1alpha1.Workspace{
		Metadata: &v1alpha1.ObjectMeta{Name: "ws-1", Atespace: "default"},
	}); err != nil {
		t.Fatal(err)
	}

	st := &v1alpha1.WorkspaceStatus{
		Phase:          v1alpha1.WorkspacePhaseFailed,
		LastSetupError: "clone failed",
	}
	if err := s.UpdateWorkspaceStatus(ctx, "default", "ws-1", st); err != nil {
		t.Fatalf("UpdateWorkspaceStatus: %v", err)
	}
	// Mutating caller's status after update must not mutate stored workspace.
	st.Phase = v1alpha1.WorkspacePhaseReady

	got, err := s.GetWorkspace(ctx, "default", "ws-1")
	if err != nil {
		t.Fatalf("GetWorkspace: %v", err)
	}
	if got.GetStatus().GetPhase() != v1alpha1.WorkspacePhaseFailed || got.GetStatus().GetLastSetupError() != "clone failed" {
		t.Fatalf("stored workspace status = %+v, want Failed / clone failed", got.GetStatus())
	}
}

func TestDeleteModel(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()

	if err := s.SaveModel(ctx, &v1alpha1.Model{Metadata: &v1alpha1.ObjectMeta{Name: "m", Atespace: "default"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteModel(ctx, "default", "m"); err != nil {
		t.Fatalf("DeleteModel: %v", err)
	}
	if err := s.DeleteModel(ctx, "default", "m"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("DeleteModel(missing) = %v, want ErrNotFound", err)
	}
}

func TestSaveAndUpdateTask(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()

	if err := s.UpdateTaskStatus(ctx, "default", "missing", &v1alpha1.TaskStatus{}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UpdateTaskStatus(missing) = %v, want ErrNotFound", err)
	}

	// SaveTask preserves TASK_STATE_UNSPECIFIED.
	if err := s.SaveTask(ctx, &v1alpha1.Task{
		Metadata: &v1alpha1.ObjectMeta{Name: "t1", Atespace: "default"},
	}); err != nil {
		t.Fatalf("SaveTask: %v", err)
	}
	got, err := s.GetTask(ctx, "default", "t1")
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.GetStatus().GetState() != v1alpha1.TaskState_TASK_STATE_UNSPECIFIED {
		t.Fatalf("stored state = %v, want UNSPECIFIED", got.GetStatus().GetState())
	}

	st := &v1alpha1.TaskStatus{State: v1alpha1.TaskState_TASK_STATE_SUSPENDED}
	if err := s.UpdateTaskStatus(ctx, "default", "t1", st); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}
	// Mutating caller's status after update must not mutate stored task.
	st.State = v1alpha1.TaskState_TASK_STATE_RUNNING

	got, err = s.GetTask(ctx, "default", "t1")
	if err != nil {
		t.Fatalf("GetTask after update: %v", err)
	}
	if got.GetStatus().GetState() != v1alpha1.TaskState_TASK_STATE_SUSPENDED {
		t.Fatalf("stored state after update = %v, want SUSPENDED", got.GetStatus().GetState())
	}
}

func TestListTaskNamesByWorkspaceAndGateway(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()

	tasks := []*v1alpha1.Task{
		{
			Metadata: &v1alpha1.ObjectMeta{Atespace: "ns1", Name: "t-b"},
			Spec: &v1alpha1.TaskSpec{
				Workspace: &v1alpha1.WorkspaceRef{Name: "ws-1"},
				Gateway:   &v1alpha1.GatewayRef{Name: "gw-1"},
			},
		},
		{
			Metadata: &v1alpha1.ObjectMeta{Atespace: "ns1", Name: "t-a"},
			Spec: &v1alpha1.TaskSpec{
				Workspace: &v1alpha1.WorkspaceRef{Name: "ws-1"},
			},
		},
		{
			Metadata: &v1alpha1.ObjectMeta{Atespace: "ns2", Name: "t-other"},
			Spec: &v1alpha1.TaskSpec{
				Workspace: &v1alpha1.WorkspaceRef{Name: "ws-1"},
				Gateway:   &v1alpha1.GatewayRef{Name: "gw-1"},
			},
		},
		{
			Metadata: &v1alpha1.ObjectMeta{Atespace: "ns1", Name: "t-unbound"},
			Spec:     &v1alpha1.TaskSpec{},
		},
	}
	for _, task := range tasks {
		if err := s.SaveTask(ctx, task); err != nil {
			t.Fatalf("SaveTask(%s): %v", task.Metadata.Name, err)
		}
	}

	// All matching tasks in ns1, no limit.
	got, err := s.ListTaskNamesByWorkspace(ctx, "ns1", "ws-1", 0)
	if err != nil || !slices.Equal(got, []string{"t-a", "t-b"}) {
		t.Fatalf("ListTaskNamesByWorkspace(ns1, ws-1, 0) = %v, %v; want [t-a t-b]", got, err)
	}

	// limit=1 caps results.
	got, err = s.ListTaskNamesByWorkspace(ctx, "ns1", "ws-1", 1)
	if err != nil || !slices.Equal(got, []string{"t-a"}) {
		t.Fatalf("ListTaskNamesByWorkspace(ns1, ws-1, 1) = %v, %v; want [t-a]", got, err)
	}

	// Gateway index isolates by atespace.
	got, err = s.ListTaskNamesByGateway(ctx, "ns1", "gw-1", 0)
	if err != nil || !slices.Equal(got, []string{"t-b"}) {
		t.Fatalf("ListTaskNamesByGateway(ns1, gw-1, 0) = %v, %v; want [t-b]", got, err)
	}

	// Empty target returns no results.
	got, err = s.ListTaskNamesByWorkspace(ctx, "ns1", "", 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("ListTaskNamesByWorkspace(empty) = %v, %v; want empty", got, err)
	}

	// Re-saving a task updates the index.
	if err := s.SaveTask(ctx, &v1alpha1.Task{
		Metadata: &v1alpha1.ObjectMeta{Atespace: "ns1", Name: "t-a"},
		Spec:     &v1alpha1.TaskSpec{Workspace: &v1alpha1.WorkspaceRef{Name: "ws-2"}},
	}); err != nil {
		t.Fatalf("SaveTask(rebind): %v", err)
	}
	got, err = s.ListTaskNamesByWorkspace(ctx, "ns1", "ws-1", 0)
	if err != nil || !slices.Equal(got, []string{"t-b"}) {
		t.Fatalf("after rebind, ws-1 = %v, %v; want [t-b]", got, err)
	}
	got, err = s.ListTaskNamesByWorkspace(ctx, "ns1", "ws-2", 0)
	if err != nil || !slices.Equal(got, []string{"t-a"}) {
		t.Fatalf("after rebind, ws-2 = %v, %v; want [t-a]", got, err)
	}

	// Deleting a task removes it from both indexes.
	if err := s.DeleteTask(ctx, "ns1", "t-b"); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	got, err = s.ListTaskNamesByWorkspace(ctx, "ns1", "ws-1", 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("after delete, ws-1 = %v, %v; want empty", got, err)
	}
	got, err = s.ListTaskNamesByGateway(ctx, "ns1", "gw-1", 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("after delete, gw-1 = %v, %v; want empty", got, err)
	}
}

// TestListNewestFirst mirrors the Postgres store's test of the same name:
// lists return the most recently saved resource first. Re-saving a workspace,
// gateway, or model moves it to the front; re-saving a task, or updating a
// status, does not; deleting and saving again does.
func TestListNewestFirst(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()
	saveTask := func(atespace, name string) {
		t.Helper()
		if err := s.SaveTask(ctx, &v1alpha1.Task{Metadata: &v1alpha1.ObjectMeta{Atespace: atespace, Name: name}}); err != nil {
			t.Fatalf("SaveTask: %v", err)
		}
	}
	saveTask("a", "a1")
	saveTask("a", "a2")
	saveTask("a", "a3")
	saveTask("b", "b1")
	saveTask("a", "a1")
	if err := s.UpdateTaskStatus(ctx, "a", "a2", &v1alpha1.TaskStatus{State: v1alpha1.TaskState_TASK_STATE_SUSPENDED}); err != nil {
		t.Fatalf("UpdateTaskStatus: %v", err)
	}

	checkTasks := func(atespace string, limit, offset int64, want ...string) {
		t.Helper()
		tasks, err := s.ListTasks(ctx, atespace, limit, offset)
		if err != nil {
			t.Fatalf("ListTasks(%q, %d, %d): %v", atespace, limit, offset, err)
		}
		var got []string
		for _, task := range tasks {
			got = append(got, task.GetMetadata().GetAtespace()+"/"+task.GetMetadata().GetName())
		}
		if !slices.Equal(got, want) {
			t.Errorf("ListTasks(%q, %d, %d) = %v, want %v", atespace, limit, offset, got, want)
		}
	}
	checkTasks("a", 10, 0, "a/a3", "a/a2", "a/a1")
	checkTasks("*", 10, 0, "b/b1", "a/a3", "a/a2", "a/a1")
	checkTasks("*", 2, 2, "a/a2", "a/a1")
	checkTasks("a", 1, 1, "a/a2")

	// Deleting a task and saving it again makes it new.
	if err := s.DeleteTask(ctx, "a", "a3"); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	saveTask("a", "a3")
	checkTasks("a", 10, 0, "a/a3", "a/a2", "a/a1")
	saveTask("a", "a4")
	if err := s.DeleteTask(ctx, "a", "a4"); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	checkTasks("a", 10, 0, "a/a3", "a/a2", "a/a1")

	names := func(items any) []string {
		var out []string
		switch items := items.(type) {
		case []*v1alpha1.Workspace:
			for _, i := range items {
				out = append(out, i.GetMetadata().GetName())
			}
		case []*v1alpha1.Gateway:
			for _, i := range items {
				out = append(out, i.GetMetadata().GetName())
			}
		case []*v1alpha1.Model:
			for _, i := range items {
				out = append(out, i.GetMetadata().GetName())
			}
		}
		return out
	}
	meta := func(name string) *v1alpha1.ObjectMeta { return &v1alpha1.ObjectMeta{Name: name} }
	for _, n := range []string{"w1", "w2"} {
		if err := s.SaveWorkspace(ctx, &v1alpha1.Workspace{Metadata: meta(n)}); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := s.ListWorkspaces(ctx, "*", 50, 0); err != nil || !slices.Equal(names(list), []string{"w2", "w1"}) {
		t.Errorf("ListWorkspaces = %v, %v; want [w2 w1]", names(list), err)
	}
	if page, err := s.ListWorkspaces(ctx, "*", 1, 1); err != nil || !slices.Equal(names(page), []string{"w1"}) {
		t.Errorf("ListWorkspaces(limit=1, offset=1) = %v, %v; want [w1]", names(page), err)
	}
	if err := s.SaveWorkspace(ctx, &v1alpha1.Workspace{Metadata: meta("w1")}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListWorkspaces(ctx, "*", 50, 0); err != nil || !slices.Equal(names(list), []string{"w1", "w2"}) {
		t.Errorf("ListWorkspaces after re-saving w1 = %v, %v; want [w1 w2]", names(list), err)
	}
	// A status update does not move a workspace.
	if err := s.UpdateWorkspaceStatus(ctx, "default", "w2", &v1alpha1.WorkspaceStatus{Phase: v1alpha1.WorkspacePhaseReady}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListWorkspaces(ctx, "*", 50, 0); err != nil || !slices.Equal(names(list), []string{"w1", "w2"}) {
		t.Errorf("ListWorkspaces after status update = %v, %v; want [w1 w2]", names(list), err)
	}

	for _, n := range []string{"g1", "g2"} {
		if err := s.SaveGateway(ctx, &v1alpha1.Gateway{Metadata: meta(n)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SaveGateway(ctx, &v1alpha1.Gateway{Metadata: meta("g1")}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListGateways(ctx, "*"); err != nil || !slices.Equal(names(list), []string{"g1", "g2"}) {
		t.Errorf("ListGateways after re-saving g1 = %v, %v; want [g1 g2]", names(list), err)
	}

	for _, n := range []string{"m1", "m2"} {
		if err := s.SaveModel(ctx, &v1alpha1.Model{Metadata: meta(n)}); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := s.ListModels(ctx, "*"); err != nil || !slices.Equal(names(list), []string{"m2", "m1"}) {
		t.Errorf("ListModels = %v, %v; want [m2 m1]", names(list), err)
	}
	if err := s.SaveModel(ctx, &v1alpha1.Model{Metadata: meta("m1")}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListModels(ctx, "*"); err != nil || !slices.Equal(names(list), []string{"m1", "m2"}) {
		t.Errorf("ListModels after re-saving m1 = %v, %v; want [m1 m2]", names(list), err)
	}
	if err := s.DeleteModel(ctx, "default", "m2"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveModel(ctx, &v1alpha1.Model{Metadata: meta("m2")}); err != nil {
		t.Fatal(err)
	}
	if list, err := s.ListModels(ctx, "*"); err != nil || !slices.Equal(names(list), []string{"m2", "m1"}) {
		t.Errorf("ListModels after delete and save of m2 = %v, %v; want [m2 m1]", names(list), err)
	}
}

// TestListTaskNamesNewestFirst checks that task names bound to a workspace or
// gateway come back newest first, as in the Postgres store, and that a
// re-saved task keeps its position.
func TestListTaskNamesNewestFirst(t *testing.T) {
	ctx := t.Context()
	s := memory.NewStore()
	for _, name := range []string{"t-c", "t-a", "t-b"} {
		task := &v1alpha1.Task{
			Metadata: &v1alpha1.ObjectMeta{Atespace: "ns", Name: name},
			Spec: &v1alpha1.TaskSpec{
				Workspace: &v1alpha1.WorkspaceRef{Name: "ws"},
				Gateway:   &v1alpha1.GatewayRef{Name: "gw"},
			},
		}
		if err := s.SaveTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	// Saving t-c again keeps it oldest.
	if err := s.SaveTask(ctx, &v1alpha1.Task{
		Metadata: &v1alpha1.ObjectMeta{Atespace: "ns", Name: "t-c"},
		Spec:     &v1alpha1.TaskSpec{Workspace: &v1alpha1.WorkspaceRef{Name: "ws"}, Gateway: &v1alpha1.GatewayRef{Name: "gw"}},
	}); err != nil {
		t.Fatal(err)
	}
	want := []string{"t-b", "t-a", "t-c"}
	if got, err := s.ListTaskNamesByWorkspace(ctx, "ns", "ws", 0); err != nil || !slices.Equal(got, want) {
		t.Errorf("ListTaskNamesByWorkspace = %v, %v; want %v", got, err, want)
	}
	if got, err := s.ListTaskNamesByGateway(ctx, "ns", "gw", 2); err != nil || !slices.Equal(got, want[:2]) {
		t.Errorf("ListTaskNamesByGateway(limit=2) = %v, %v; want %v", got, err, want[:2])
	}
}
