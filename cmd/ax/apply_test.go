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

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/ax/pkg/apis/v1alpha1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"
)

type mockAXClient struct {
	v1alpha1.AXClient
	createTaskFn      func(ctx context.Context, in *v1alpha1.CreateTaskRequest, opts ...grpc.CallOption) (*v1alpha1.Task, error)
	getWorkspaceFn    func(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error)
	createWorkspaceFn func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error)
	getGatewayFn      func(ctx context.Context, in *v1alpha1.GetGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error)
	createGatewayFn   func(ctx context.Context, in *v1alpha1.CreateGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error)
	updateGatewayFn   func(ctx context.Context, in *v1alpha1.UpdateGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error)
	getModelFn        func(ctx context.Context, in *v1alpha1.GetModelRequest, opts ...grpc.CallOption) (*v1alpha1.Model, error)
	updateModelFn     func(ctx context.Context, in *v1alpha1.UpdateModelRequest, opts ...grpc.CallOption) (*v1alpha1.Model, error)
}

func (m *mockAXClient) GetGateway(ctx context.Context, in *v1alpha1.GetGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error) {
	return m.getGatewayFn(ctx, in, opts...)
}

func (m *mockAXClient) CreateGateway(ctx context.Context, in *v1alpha1.CreateGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error) {
	return m.createGatewayFn(ctx, in, opts...)
}

func (m *mockAXClient) UpdateGateway(ctx context.Context, in *v1alpha1.UpdateGatewayRequest, opts ...grpc.CallOption) (*v1alpha1.Gateway, error) {
	return m.updateGatewayFn(ctx, in, opts...)
}

func (m *mockAXClient) GetModel(ctx context.Context, in *v1alpha1.GetModelRequest, opts ...grpc.CallOption) (*v1alpha1.Model, error) {
	return m.getModelFn(ctx, in, opts...)
}

func (m *mockAXClient) UpdateModel(ctx context.Context, in *v1alpha1.UpdateModelRequest, opts ...grpc.CallOption) (*v1alpha1.Model, error) {
	return m.updateModelFn(ctx, in, opts...)
}

func (m *mockAXClient) CreateTask(ctx context.Context, in *v1alpha1.CreateTaskRequest, opts ...grpc.CallOption) (*v1alpha1.Task, error) {
	if m.createTaskFn != nil {
		return m.createTaskFn(ctx, in, opts...)
	}
	return m.AXClient.CreateTask(ctx, in, opts...)
}

func (m *mockAXClient) GetWorkspace(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
	if m.getWorkspaceFn != nil {
		return m.getWorkspaceFn(ctx, in, opts...)
	}
	return m.AXClient.GetWorkspace(ctx, in, opts...)
}

func (m *mockAXClient) CreateWorkspace(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
	if m.createWorkspaceFn != nil {
		return m.createWorkspaceFn(ctx, in, opts...)
	}
	return m.AXClient.CreateWorkspace(ctx, in, opts...)
}

func TestApplyDocument_CreateNewTask(t *testing.T) {
	manifestYAML := `
apiVersion: ax.io/v1alpha1
kind: Task
metadata:
  name: my-task
  atespace: default
spec:
  profile:
    image: ubuntu:latest
  commands: ["echo", "hello"]
`
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(manifestYAML), &node); err != nil {
		t.Fatalf("failed to parse YAML: %v", err)
	}

	created := false
	client := &mockAXClient{
		createTaskFn: func(ctx context.Context, in *v1alpha1.CreateTaskRequest, opts ...grpc.CallOption) (*v1alpha1.Task, error) {
			created = true
			return in.Task, ctx.Err()
		},
	}

	// The create has a deadline of its own, so it runs although the context of
	// the whole file is done.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	docNode := node.Content[0]
	kind, name, outcome, err := applyDocument(ctx, client, docNode, nil)
	if err != nil {
		t.Fatalf("expected applyDocument to succeed, got: %v", err)
	}
	if !created {
		t.Errorf("expected CreateTask to be called")
	}
	if kind != "Task" || name != "my-task" || outcome != "created" {
		t.Errorf("expected Task/my-task created, got %s/%s %s", kind, name, outcome)
	}
}

func TestApplyDocument_ExistingTaskFailsImmutable(t *testing.T) {
	manifestYAML := `
apiVersion: ax.io/v1alpha1
kind: Task
metadata:
  name: existing-task
  atespace: default
spec:
  profile:
    image: ubuntu:latest
  commands: ["echo", "hello"]
`
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(manifestYAML), &node); err != nil {
		t.Fatalf("failed to parse YAML: %v", err)
	}

	client := &mockAXClient{
		createTaskFn: func(ctx context.Context, in *v1alpha1.CreateTaskRequest, opts ...grpc.CallOption) (*v1alpha1.Task, error) {
			return nil, status.Errorf(codes.FailedPrecondition, "task %s/%s already exists and is immutable", in.Task.GetMetadata().GetAtespace(), in.Task.GetMetadata().GetName())
		},
	}

	docNode := node.Content[0]
	_, _, _, err := applyDocument(context.Background(), client, docNode, nil)
	if err == nil {
		t.Fatalf("expected error applying to existing task, got nil")
	}
	if !strings.Contains(err.Error(), "already exists and is immutable") {
		t.Errorf("applyDocument() error = %v, want mentioning %q", err, "already exists and is immutable")
	}
}

func TestApplyDocument_WorkspaceLifecycle(t *testing.T) {
	manifestYAML := `
apiVersion: ax.io/v1alpha1
kind: Workspace
metadata:
  name: dev-ws
  atespace: default
spec:
  profile:
    resources:
      limits:
        cpu: "2"
        memory: "4Gi"
  setup:
    git:
      - name: origin
        repo: https://github.com/org/repo.git
        ref: main
    commands:
      - make deps
`
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(manifestYAML), &node); err != nil {
		t.Fatalf("yaml.Unmarshal() failed: %v", err)
	}
	docNode := node.Content[0]

	var decoded v1alpha1.Workspace
	if err := docNode.Decode(&decoded); err != nil {
		t.Fatalf("docNode.Decode() failed: %v", err)
	}

	t.Run("create", func(t *testing.T) {
		client := &mockAXClient{
			getWorkspaceFn: func(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return nil, status.Error(codes.NotFound, "not found")
			},
			createWorkspaceFn: func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				if got := in.GetWorkspace().GetSpec().GetProfile().GetResources().GetLimits().GetCpu(); got != "2" {
					t.Errorf("Profile.Resources.Limits.Cpu = %q, want %q", got, "2")
				}
				if got := in.GetWorkspace().GetSpec().GetSetup().GetGit()[0].GetRef(); got != "main" {
					t.Errorf("Git.Ref = %q, want %q", got, "main")
				}
				return in.GetWorkspace(), nil
			},
		}
		kind, name, outcome, err := applyDocument(t.Context(), client, docNode, nil)
		if err != nil {
			t.Fatalf("applyDocument() failed: %v", err)
		}
		if kind != "Workspace" || name != "dev-ws" || outcome != "created" {
			t.Errorf("applyDocument() = (%q, %q, %q), want (\"Workspace\", \"dev-ws\", \"created\")", kind, name, outcome)
		}
	})

	t.Run("identical_reapply", func(t *testing.T) {
		client := &mockAXClient{
			getWorkspaceFn: func(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return &decoded, nil
			},
			createWorkspaceFn: func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return in.GetWorkspace(), nil
			},
		}
		_, _, outcome, err := applyDocument(t.Context(), client, docNode, nil)
		if err != nil || outcome != "unchanged" {
			t.Fatalf("applyDocument() = (%q, %v), want (\"unchanged\", nil)", outcome, err)
		}
	})

	t.Run("preparing_reapply", func(t *testing.T) {
		existing := &v1alpha1.Workspace{
			Metadata: &v1alpha1.ObjectMeta{Name: "dev-ws", Atespace: "default"},
			Spec:     decoded.GetSpec(),
			Status:   &v1alpha1.WorkspaceStatus{Phase: v1alpha1.WorkspacePhasePreparing},
		}
		client := &mockAXClient{
			getWorkspaceFn: func(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return existing, nil
			},
			createWorkspaceFn: func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return in.GetWorkspace(), nil
			},
		}
		_, _, outcome, err := applyDocument(t.Context(), client, docNode, nil)
		if err != nil || outcome != "configured" {
			t.Fatalf("applyDocument(preparing) = (%q, %v), want (\"configured\", nil)", outcome, err)
		}
	})

	t.Run("mutated_reapply", func(t *testing.T) {
		client := &mockAXClient{
			getWorkspaceFn: func(ctx context.Context, in *v1alpha1.GetWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return &v1alpha1.Workspace{Metadata: &v1alpha1.ObjectMeta{Name: "dev-ws", Atespace: "default"}}, nil
			},
			createWorkspaceFn: func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, opts ...grpc.CallOption) (*v1alpha1.Workspace, error) {
				return nil, status.Error(codes.FailedPrecondition, "workspace default/dev-ws already exists and is immutable")
			},
		}
		if _, _, _, err := applyDocument(t.Context(), client, docNode, nil); status.Code(err) != codes.FailedPrecondition {
			t.Fatalf("applyDocument() error = %v, want FailedPrecondition", err)
		}
	})
}

func TestPrintWorkspaceRow(t *testing.T) {
	var buf strings.Builder
	printWorkspaceRow(&buf, &v1alpha1.Workspace{
		Metadata: &v1alpha1.ObjectMeta{Name: "empty-phase", Atespace: "default"},
	})
	printWorkspaceRow(&buf, &v1alpha1.Workspace{
		Metadata: &v1alpha1.ObjectMeta{Name: "ready-ws", Atespace: "prod"},
		Spec: &v1alpha1.WorkspaceSpec{
			Setup: &v1alpha1.WorkspaceSetup{Git: []*v1alpha1.GitRepo{{Repo: "https://github.com/org/repo.git"}}},
			Mcp:   &v1alpha1.MCPConfig{Servers: []*v1alpha1.MCPServer{{Name: "s1"}, {Name: "s2"}}},
		},
		Status: &v1alpha1.WorkspaceStatus{Phase: v1alpha1.WorkspacePhaseReady},
	})
	want := "empty-phase\tdefault\t-\t0\t0\nready-ws\tprod\tReady\t1\t2\n"
	if got := buf.String(); got != want {
		t.Errorf("printWorkspaceRow() =\n%q\nwant:\n%q", got, want)
	}
}

func decodeDoc(t *testing.T, manifest string) *yaml.Node {
	t.Helper()
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(manifest), &node); err != nil {
		t.Fatalf("yaml.Unmarshal() failed: %v", err)
	}
	return node.Content[0]
}

const (
	gatewayManifest = `
apiVersion: ax.io/v1alpha1
kind: Gateway
metadata:
  name: gw
  atespace: default
spec: {}
`
	modelManifest = `
apiVersion: ax.io/v1alpha1
kind: Model
metadata:
  name: mdl
  atespace: default
spec: {}
`
	workspaceManifest = `
apiVersion: ax.io/v1alpha1
kind: Workspace
metadata:
  name: ws
  atespace: default
spec: {}
`
)

func TestApplyDocument_Gateway(t *testing.T) {
	notFound := func(context.Context, *v1alpha1.GetGatewayRequest, ...grpc.CallOption) (*v1alpha1.Gateway, error) {
		return nil, status.Error(codes.NotFound, "not found")
	}
	t.Run("create", func(t *testing.T) {
		client := &mockAXClient{
			getGatewayFn: notFound,
			createGatewayFn: func(_ context.Context, in *v1alpha1.CreateGatewayRequest, _ ...grpc.CallOption) (*v1alpha1.Gateway, error) {
				return in.GetGateway(), nil
			},
		}
		kind, name, outcome, err := applyDocument(t.Context(), client, decodeDoc(t, gatewayManifest), nil)
		if err != nil || kind != "Gateway" || name != "gw" || outcome != "created" {
			t.Fatalf("applyDocument() = (%q, %q, %q, %v), want (Gateway, gw, created, nil)", kind, name, outcome, err)
		}
	})
	t.Run("update", func(t *testing.T) {
		client := &mockAXClient{
			getGatewayFn: func(context.Context, *v1alpha1.GetGatewayRequest, ...grpc.CallOption) (*v1alpha1.Gateway, error) {
				return &v1alpha1.Gateway{Spec: &v1alpha1.GatewaySpec{}}, nil
			},
			updateGatewayFn: func(_ context.Context, in *v1alpha1.UpdateGatewayRequest, _ ...grpc.CallOption) (*v1alpha1.Gateway, error) {
				return in.GetGateway(), nil
			},
		}
		_, name, _, err := applyDocument(t.Context(), client, decodeDoc(t, gatewayManifest), nil)
		if err != nil || name != "gw" {
			t.Fatalf("applyDocument() = (%q, %v), want (gw, nil)", name, err)
		}
	})
}

func TestApplyDocument_Model(t *testing.T) {
	client := &mockAXClient{
		getModelFn: func(context.Context, *v1alpha1.GetModelRequest, ...grpc.CallOption) (*v1alpha1.Model, error) {
			return nil, status.Error(codes.NotFound, "not found")
		},
		updateModelFn: func(_ context.Context, in *v1alpha1.UpdateModelRequest, _ ...grpc.CallOption) (*v1alpha1.Model, error) {
			return in.GetModel(), nil
		},
	}
	kind, name, outcome, err := applyDocument(t.Context(), client, decodeDoc(t, modelManifest), nil)
	if err != nil || kind != "Model" || name != "mdl" || outcome != "created" {
		t.Fatalf("applyDocument() = (%q, %q, %q, %v), want (Model, mdl, created, nil)", kind, name, outcome, err)
	}
}

// sleepCtx waits for d or until ctx is done, returning ctx's error in the latter case.
func sleepCtx(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func multiDocClient(slow time.Duration) *mockAXClient {
	notFoundWS := status.Error(codes.NotFound, "not found")
	return &mockAXClient{
		getWorkspaceFn: func(ctx context.Context, _ *v1alpha1.GetWorkspaceRequest, _ ...grpc.CallOption) (*v1alpha1.Workspace, error) {
			if err := sleepCtx(ctx, slow); err != nil {
				return nil, err
			}
			return nil, notFoundWS
		},
		createWorkspaceFn: func(_ context.Context, in *v1alpha1.CreateWorkspaceRequest, _ ...grpc.CallOption) (*v1alpha1.Workspace, error) {
			return in.GetWorkspace(), nil
		},
		getGatewayFn: func(ctx context.Context, _ *v1alpha1.GetGatewayRequest, _ ...grpc.CallOption) (*v1alpha1.Gateway, error) {
			if err := sleepCtx(ctx, slow); err != nil {
				return nil, err
			}
			return nil, status.Error(codes.NotFound, "not found")
		},
		createGatewayFn: func(ctx context.Context, in *v1alpha1.CreateGatewayRequest, _ ...grpc.CallOption) (*v1alpha1.Gateway, error) {
			return in.GetGateway(), ctx.Err()
		},
		getModelFn: func(ctx context.Context, _ *v1alpha1.GetModelRequest, _ ...grpc.CallOption) (*v1alpha1.Model, error) {
			if err := sleepCtx(ctx, slow); err != nil {
				return nil, err
			}
			return nil, status.Error(codes.NotFound, "not found")
		},
		updateModelFn: func(ctx context.Context, in *v1alpha1.UpdateModelRequest, _ ...grpc.CallOption) (*v1alpha1.Model, error) {
			return in.GetModel(), ctx.Err()
		},
	}
}

// Each document's lookups take 150ms against a 250ms per-document timeout, so
// the three documents together (450ms) only succeed if each gets a fresh deadline.
func TestApplyManifest_FreshTimeoutPerDocument(t *testing.T) {
	manifest := workspaceManifest + "---" + gatewayManifest + "---" + modelManifest
	var out strings.Builder
	err := applyManifest(multiDocClient(150*time.Millisecond), []byte(manifest), nil, 250*time.Millisecond, &out)
	if err != nil {
		t.Fatalf("applyManifest() failed: %v", err)
	}
	want := "workspace.ax.io/ws created\ngateway.ax.io/gw created\nmodel.ax.io/mdl created\n"
	if out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestApplyManifest_WorkspaceCreateKeepsLifecycleDeadline(t *testing.T) {
	client := multiDocClient(0)
	client.createWorkspaceFn = func(ctx context.Context, in *v1alpha1.CreateWorkspaceRequest, _ ...grpc.CallOption) (*v1alpha1.Workspace, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("CreateWorkspace context has no deadline")
			return in.GetWorkspace(), nil
		}
		if remaining := time.Until(deadline); remaining < lifecycleRPCTimeout-time.Minute || remaining > lifecycleRPCTimeout {
			t.Errorf("CreateWorkspace deadline in %v, want about %v", remaining, lifecycleRPCTimeout)
		}
		return in.GetWorkspace(), nil
	}
	if err := applyManifest(client, []byte(workspaceManifest), nil, applyRPCTimeout, &strings.Builder{}); err != nil {
		t.Fatalf("applyManifest() failed: %v", err)
	}
}

func TestApplyManifest_ErrorStopsLoop(t *testing.T) {
	client := multiDocClient(0)
	client.createWorkspaceFn = func(context.Context, *v1alpha1.CreateWorkspaceRequest, ...grpc.CallOption) (*v1alpha1.Workspace, error) {
		return nil, status.Error(codes.Internal, "boom")
	}
	gatewayCalled := false
	client.getGatewayFn = func(context.Context, *v1alpha1.GetGatewayRequest, ...grpc.CallOption) (*v1alpha1.Gateway, error) {
		gatewayCalled = true
		return nil, status.Error(codes.NotFound, "not found")
	}
	var out strings.Builder
	err := applyManifest(client, []byte(workspaceManifest+"---"+gatewayManifest), nil, time.Second, &out)
	if err == nil || !strings.Contains(err.Error(), "applying document 1") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("applyManifest() error = %v, want document 1 boom error", err)
	}
	if gatewayCalled {
		t.Error("second document was applied after the first failed")
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want empty", out.String())
	}
}
