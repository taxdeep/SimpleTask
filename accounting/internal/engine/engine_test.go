package engine

import (
	"testing"

	"simpletask/accounting/internal/engine/platform"
	"simpletask/accounting/internal/modules/reporting"
)

func TestEngineUseReporting(t *testing.T) {
	// No DB: Engine.Use only needs to register and validate, which is
	// independent of a live connection for the skeleton.
	eng := New(nil)
	if err := eng.Use(reporting.Module()); err != nil {
		t.Fatalf("use reporting: %v", err)
	}
}

func TestEngineRequiresProvider(t *testing.T) {
	// A module that calls Require with no provider must make the engine refuse
	// to start. We simulate by registering a stub module via the registrar.
	eng := New(nil)
	reg := &registrar{e: eng}
	// require a fake port
	reg.Require(struct{}{})
	if err := eng.validate(); err == nil {
		t.Fatalf("expected missing-provider error, got nil")
	}
}

func TestEngineStartRequiresGLPoster(t *testing.T) {
	eng := New(nil)
	if err := eng.Start(); err == nil {
		t.Fatalf("expected error when gl poster not wired")
	}
}

var _ = platform.ZeroMoney