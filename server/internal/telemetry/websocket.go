package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

const (
	telemetryReadTimeout = 5 * time.Minute
	telemetryPingPeriod  = 90 * time.Second
)

// EventHandler is called for each decoded Fleet Telemetry vehicle data event.
// Returning a non-nil error sends an error response back to Tesla; ErrSkipEvent
// is silently acknowledged.
type EventHandler func(ctx context.Context, event Event) error

const maxTelemetryFrameBytes int64 = 1 << 20

var telemetryUpgrader = websocket.Upgrader{
	CheckOrigin:     func(_ *http.Request) bool { return true },
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

// ServeTelemetryWebSocket upgrades the HTTP connection to a WebSocket and
// processes Fleet Telemetry frames, calling handler for each vehicle data event.
func ServeTelemetryWebSocket(w http.ResponseWriter, r *http.Request, handler EventHandler, logger *slog.Logger) {
	conn, err := telemetryUpgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Warn("upgrade telemetry websocket failed", "error", err)
		return
	}
	defer conn.Close()

	remoteAddr := r.RemoteAddr
	logger.Info("telemetry websocket connected", "remote", remoteAddr)
	defer logger.Info("telemetry websocket disconnected", "remote", remoteAddr)

	conn.SetReadLimit(maxTelemetryFrameBytes)
	conn.SetReadDeadline(time.Now().Add(telemetryReadTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(telemetryReadTimeout))
		return nil
	})

	// Ping loop keeps the connection alive and detects dead peers faster
	// than waiting for the full read timeout.
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(telemetryPingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second)); err != nil {
					return
				}
			}
		}
	}()

	for {
		messageType, payload, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				logger.Info("telemetry websocket closed normally", "remote", remoteAddr)
				return
			}
			logger.Warn("read telemetry websocket failed", "remote", remoteAddr, "error", err)
			return
		}
		conn.SetReadDeadline(time.Now().Add(telemetryReadTimeout))
		if messageType != websocket.BinaryMessage {
			continue
		}

		frame, err := DecodeFleetTelemetryFrame(payload)
		if err != nil {
			logger.Warn("decode telemetry frame failed", "error", err)
			continue
		}

		if frame.Topic != fleetVehicleDataTopic {
			if err := writeTelemetryAck(conn, frame); err != nil {
				logger.Warn("write telemetry ack failed", "topic", frame.Topic, "txid", frame.TXID, "error", err)
				return
			}
			continue
		}

		err = handler(r.Context(), frame.Event)
		if err != nil && !errors.Is(err, ErrSkipEvent) {
			logger.Warn("handle telemetry event failed", "topic", frame.Topic, "txid", frame.TXID, "error", err)
			if writeErr := writeTelemetryError(conn, frame, err); writeErr != nil {
				logger.Warn("write telemetry error failed", "topic", frame.Topic, "txid", frame.TXID, "error", writeErr)
				return
			}
			continue
		}

		if err := writeTelemetryAck(conn, frame); err != nil {
			logger.Warn("write telemetry ack failed", "topic", frame.Topic, "txid", frame.TXID, "error", err)
			return
		}
	}
}

func writeTelemetryAck(conn *websocket.Conn, frame *FleetTelemetryFrame) error {
	payload, err := BuildFleetTelemetryAck(frame.Message)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, payload)
}

func writeTelemetryError(conn *websocket.Conn, frame *FleetTelemetryFrame, ingestErr error) error {
	payload, err := BuildFleetTelemetryError(frame.Message, ingestErr)
	if err != nil {
		return err
	}
	return conn.WriteMessage(websocket.BinaryMessage, payload)
}
