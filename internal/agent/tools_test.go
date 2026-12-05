package agent

import (
	"context"
	"errors"
	"testing"
)

type toolClientCtxKey struct{}

func TestNewToolClientUsesInstalledFactory(t *testing.T) {
	t.Cleanup(func() { SetToolClientFactory(nil) })

	want := &fakeToolClient{tools: []ToolInfo{{Name: "probe"}}}
	ctx := context.WithValue(context.Background(), toolClientCtxKey{}, "marker")
	var gotCtx context.Context
	SetToolClientFactory(func(c context.Context) (ToolClient, error) {
		gotCtx = c
		return want, nil
	})

	got, err := NewToolClient(ctx)
	if err != nil {
		t.Fatalf("NewToolClient: %v", err)
	}
	if got != want {
		t.Fatalf("NewToolClient returned %v, want the factory's client", got)
	}
	if gotCtx == nil || gotCtx.Value(toolClientCtxKey{}) != "marker" {
		t.Fatalf("factory did not receive the caller's context")
	}
}

func TestNewToolClientPropagatesFactoryError(t *testing.T) {
	t.Cleanup(func() { SetToolClientFactory(nil) })

	wantErr := errors.New("factory failed")
	SetToolClientFactory(func(context.Context) (ToolClient, error) {
		return nil, wantErr
	})

	got, err := NewToolClient(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("NewToolClient error = %v, want %v", err, wantErr)
	}
	if got != nil {
		t.Fatalf("NewToolClient client = %v, want nil on error", got)
	}
}

func TestNewToolClientNilFactoryReturnsNil(t *testing.T) {
	SetToolClientFactory(func(context.Context) (ToolClient, error) {
		return &fakeToolClient{}, nil
	})
	SetToolClientFactory(nil)

	got, err := NewToolClient(context.Background())
	if err != nil || got != nil {
		t.Fatalf("NewToolClient after SetToolClientFactory(nil) = (%v, %v), want (nil, nil)", got, err)
	}
}
