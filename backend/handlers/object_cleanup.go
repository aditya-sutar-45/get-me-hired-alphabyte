package handlers

import (
	"context"
	"log"
	"time"
)

func deleteUncommittedObject(h Handler, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Storage.Delete(ctx, key); err != nil {
		log.Printf("failed to clean up R2 object %q: %v", key, err)
	}
}

func deleteCommittedObject(h Handler, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.Storage.Delete(ctx, key); err != nil {
		log.Printf("failed to delete R2 object %q: %v", key, err)
	}
}
