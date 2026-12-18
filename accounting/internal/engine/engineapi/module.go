package engineapi

import (
	"io/fs"

	"simpletask/accounting/internal/engine/platform"
)

// Module is the contract every functional module implements (ADR 4.2).
// Modules are assembled at startup by cmd/server calling Engine.Use with each
// module's value. There is no init() self-registration: the enabled set is
// explicit and reviewable in one file.
type Module interface {
	// Name is simultaneously the schema name, the route prefix and the
	// permission-point prefix.
	Name() string
	// Migrations returns the module's goose migration files. Each module has
	// its own version table, so migration order is irrelevant.
	Migrations() fs.FS
	// Permissions declares the permission points this module introduces.
	Permissions() []platform.Permission
	// Register wires the module into the engine: routes, event subscriptions
	// and extension-point providers / requirements.
	Register(reg Registrar) error
}

// Registrar is the only way a module connects to the engine (ADR 4.2).
type Registrar interface {
	// Engine gives access to InTx, the GL poster, outbox and extension points.
	Engine() Engine
	// Routes mounts the module's HTTP handlers under /api/c/{companyID}/<name>.
	Routes(mount func(Router))
	// Subscribe registers a handler for an outbox event.
	Subscribe(event string, h platform.EventHandler)
	// Provide registers an extension-point implementation. impl must implement
	// one of the interfaces in engine/contracts.
	Provide(impl any)
	// Require declares an extension point this module depends on. The engine
	// refuses to start if a required point has no provider, or more than one.
	Require(port any)
}

// Router is the minimal route registration surface. chi.Router satisfies it.
type Router interface {
	Group(fn func(Router))
	Get(pattern string, h platform.HandlerFunc)
	Post(pattern string, h platform.HandlerFunc)
	Put(pattern string, h platform.HandlerFunc)
	Patch(pattern string, h platform.HandlerFunc)
	Delete(pattern string, h platform.HandlerFunc)
}