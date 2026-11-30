// Package handlers
package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

func (h Handler) HandlerReadiness(w http.ResponseWriter, r *http.Request) {
	if h.DBConn == nil {
		RespondWithErr(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := h.DBConn.PingContext(ctx); err != nil {
		slog.Error("readiness check failed", "component", "database", "error", err)
		RespondWithErr(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	respondWithJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
