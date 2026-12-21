package server

import (
	"net/http"

	"github.com/live-control/web"
)

func (s *Server) RegisterRoutes() http.Handler {

	mux := http.NewServeMux()

	// Doctor webpage. Served with no-cache headers so the browser
	// never pairs a rebuilt server with stale scripts.
	// mux.Handle("/", noCache(http.FileServer(http.Dir("./web"))))
	mux.Handle("/", noCache(http.FileServer(http.FS(web.Files))))

	// WebRTC signaling.
	mux.HandleFunc("/ws", s.WebSocketHandler)

	return mux
}

func noCache(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		w.Header().Set(
			"Cache-Control",
			"no-cache, no-store, must-revalidate",
		)
		w.Header().Set("Pragma", "no-cache")

		next.ServeHTTP(w, r)
	})
}

func (s *Server) Start(addr string) error {

	handler := s.RegisterRoutes()

	return http.ListenAndServe(addr, handler)
}
