package web

import (
	"context"
	"net/http"
	"sync"
)

// unvettedOfferKey is the context key of the function that reports whether any listed library is unvetted.
type unvettedOfferKey struct{}

// withUnvettedOffer returns r's context with a function that reports whether any listed library is unvetted, which
// asks the catalog once, and only when a page asks, since only lists of libraries, groups, and skills do. A failure
// counts as yes, so the option stays while Skillmart can't tell.
func (s *server) withUnvettedOffer(r *http.Request) context.Context {
	if s.catalog == nil {
		return r.Context()
	}
	any := sync.OnceValue(func() bool {
		listed, err := s.catalog.HasUnvettedLibraries(r.Context())
		if err != nil {
			s.Log.WarnContext(r.Context(), "read unvetted libraries", "route", s.route(r), "method", r.Method,
				"requestID", s.requestID(r), "error", err)
			return true
		}
		return listed
	})
	return context.WithValue(r.Context(), unvettedOfferKey{}, any)
}

// offersUnvetted reports whether a page offers to include unvetted libraries: while any listed library is unvetted,
// or while its address already includes them, so the visitor can turn that off.
func offersUnvetted(ctx context.Context, on bool) bool {
	if on {
		return true
	}
	any, ok := ctx.Value(unvettedOfferKey{}).(func() bool)
	return !ok || any()
}
