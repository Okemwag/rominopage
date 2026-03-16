module romino-backend

go 1.25

require (
	github.com/gofiber/fiber/v2 v2.52.8                     // http server
	github.com/pressly/goose/v3 v3.24.1                     // migrations
	github.com/segmentio/kafka-go v0.4.47                   // event streaming
	github.com/jackc/pgx/v5 v5.7.5                          // postgres client
	github.com/redis/go-redis/v9 v9.5.2                     // redis client
	github.com/rs/zerolog v1.33.0                           // structured logging
	github.com/go-playground/validator/v10 v10.22.0         // validation
	github.com/google/uuid v1.6.0                           // UUIDs
	github.com/spf13/viper v1.19.0                          // config
	go.opentelemetry.io/otel v1.32.0                        // telemetry api
	google.golang.org/grpc v1.68.0                          // grpc
	golang.org/x/crypto v0.39.0                             // password hashing, crypto
	golang.org/x/oauth2 v0.30.0                             // oauth2 flows
	google.golang.org/api/idtoken v0.22.0                   // Google ID token verification
)

