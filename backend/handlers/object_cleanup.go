package handlers

import (
	"context"
	"log/slog"
	"time"
)

func deleteUncommittedObject(h Handler, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Storage.Delete(ctx, key); err != nil {
		slog.Error("failed to clean up R2 object", "key", key, "error", err)
	}
}

func deleteCommittedObject(h Handler, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Storage.Delete(ctx, key); err != nil {
		slog.Error("failed to delete R2 object", "key", key, "error", err)
	}
}
