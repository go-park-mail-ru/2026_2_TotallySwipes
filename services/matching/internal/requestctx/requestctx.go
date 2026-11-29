package requestctx

import "context"

type RequestIDKey struct{}

func RequestIDFromContext(ctx context.Context) string {

	id, _ := ctx.Value(RequestIDKey{}).(string)
	return id
}

// MetadataKey — ключ передачи ID запроса между сервисами.
const MetadataKey = "x-request-id"
