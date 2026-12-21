package telemetry

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gorilla/websocket"
)

// NewHandler creates an HTTP handler that serves the Fleet Telemetry WebSocket
// endpoint. handler is called for each decoded vehicle data event.
func NewHandler(handler EventHandler, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	telemetryRoute := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/telemetry/tesla" {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		switch {
		case websocket.IsWebSocketUpgrade(r):
			ServeTelemetryWebSocket(w, r, handler, logger)
		case r.Method == http.MethodGet:
			w.Header().Set("Upgrade", "websocket")
			w.Header().Set("Connection", "Upgrade")
			writeJSON(w, http.StatusUpgradeRequired, map[string]string{"error": "websocket upgrade required"})
		default:
			w.Header().Set("Allow", http.MethodGet)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}

	mux.HandleFunc("/", telemetryRoute)
	mux.HandleFunc("/telemetry/tesla", telemetryRoute)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func ListenAddr(port int) string {
	if port <= 0 {
		port = 8081
	}
	return fmt.Sprintf(":%d", port)
}
