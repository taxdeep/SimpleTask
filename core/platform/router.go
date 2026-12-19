package platform

import "net/http"

// Router is the minimal route registration surface. chi.Router satisfies it
// (Get/Post/... signatures match http.HandlerFunc), so modules can mount
// handlers without importing chi directly.
type Router interface {
	Group(fn func(r Router))
	Get(pattern string, h http.HandlerFunc)
	Post(pattern string, h http.HandlerFunc)
	Put(pattern string, h http.HandlerFunc)
	Patch(pattern string, h http.HandlerFunc)
	Delete(pattern string, h http.HandlerFunc)
}

// HandlerFunc is an alias for net/http.HandlerFunc so platform can pass
// handlers to modules and middleware without each side importing chi.
type HandlerFunc = http.HandlerFunc