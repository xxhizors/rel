# go-commons

A reusable Go library providing common infrastructure components for building multi-tenant web applications.

## Installation

```bash
go get github.com/giva-jewellery/go-commons
```

## Packages

### Infrastructure Packages (`pkg/`)

| Package      | Description                                                   |
| ------------ | ------------------------------------------------------------- |
| `auth`       | Authentication middleware with JWT and Keycloak support       |
| `config`     | Environment-based configuration management                    |
| `filter`     | Query filtering utilities for search/list endpoints           |
| `firebase`   | Firebase API client for notifications                         |
| `gin_utils`  | Gin middleware utilities (duplicate request prevention, etc.) |
| `grpc`       | gRPC server and client utilities                              |
| `http`       | HTTP client utilities                                         |
| `kafka`      | Kafka producer/consumer                                       |
| `kc_admin`   | Keycloak Admin API client                                     |
| `log`        | Structured logging with Zap                                   |
| `metrics`    | OpenTelemetry metrics and tracing                             |
| `mongo`      | MongoDB client with multi-tenant support                      |
| `postgres`   | PostgreSQL client (GORM) with multi-tenant support            |
| `opensearch` | OpenSearch client                                             |
| `pubsub`     | Google Cloud Pub/Sub client                                   |
| `redis`      | Redis client                                                  |
| `s3`         | AWS S3 client with file upload/download                       |
| `sqs`        | AWS SQS client with multi-tenant support                      |
| `temporal`   | Temporal workflow client                                      |
| `tenant`     | Multi-tenant middleware for Gin                               |

### Common Packages (`common/`)

| Package      | Description                                              |
| ------------ | -------------------------------------------------------- |
| `cache`      | Caching service interface with Redis implementation      |
| `id`         | ID generation service (sequential IDs stored in MongoDB) |
| `lib`        | Core utilities (context, errors, database types)         |
| `lock`       | Distributed locking with Redis                           |
| `mail`       | Email service interface                                  |
| `test_utils` | Testing utilities                                        |

### Consumer Packages (`consumers/`)

| Package  | Description                                |
| -------- | ------------------------------------------ |
| `sqs`    | Generic SQS message consumer framework     |
| `pubsub` | Generic Pub/Sub message consumer framework |

## Usage Examples

### Configuration

The config package provides a base `Config` struct with common infrastructure settings. For application-specific configuration, you can extend it in your application:

```go
import "github.com/xxhizors/rel/pkg/config"

// Load base configuration
cfg, err := config.LoadConfig()
if err != nil {
    log.Fatal(err)
}

// Access configuration
fmt.Println(cfg.MongoDB.URI)
fmt.Println(cfg.GetServerAddress())

// For application-specific config, you can use the helper functions:
myQueueURL := config.GetEnv("MY_QUEUE_URL", "")
myTimeout := config.GetEnvAsDuration("MY_TIMEOUT", 30*time.Second)
myLimit := config.GetEnvAsInt("MY_LIMIT", 100)
```

### ID Generation with Custom Types

The ID generation service is extensible - register your own ID types:

```go
import "github.com/xxhizors/rel/pkg/id"

// Define your application's ID types
const (
    IdTypeOrder    id.IdType = "order"
    IdTypeCustomer id.IdType = "customer"
    IdTypeProduct  id.IdType = "product"
)

// Create service and register your types
idService := id.NewIdGenerationService(mongoDB)
idService.RegisterIdTypes(map[id.IdType]id.IdTypePrefix{
    IdTypeOrder:    "ORD",
    IdTypeCustomer: "CUST",
    IdTypeProduct:  "PROD",
})

// Or use the constructor with types
idService := id.NewIdGenerationServiceWithTypes(mongoDB, map[id.IdType]id.IdTypePrefix{
    IdTypeOrder:    "ORD",
    IdTypeCustomer: "CUST",
})

// Generate IDs
orderID, err := idService.GenerateUniqueNumericValue(ctx, IdTypeOrder)
// Result: "ORD1", "ORD2", etc.
```

### Route Permissions

Define your application's route permissions:

```go
import "github.com/xxhizors/rel/pkg/auth"

// Define your resource types
const (
    ResourceOrder   auth.ResourceType = "order"
    ResourceProduct auth.ResourceType = "product"
)

// Define route permissions for your application
var MyRoutePermissions = auth.RoutePermissionMap{
    "orders/create": {
        "POST": auth.GetPermissionName(ResourceOrder, auth.ActionCreate),
    },
    "orders/*": {
        "GET": auth.GetPermissionName(ResourceOrder, auth.ActionView),
        "PUT": auth.GetPermissionName(ResourceOrder, auth.ActionUpdate),
    },
    "products/search": {
        "POST": auth.GetPermissionName(ResourceProduct, auth.ActionView),
    },
}
```

### MongoDB with Multi-Tenant Support

```go
import (
    "github.com/xxhizors/rel/pkg/mongo"
    "github.com/xxhizors/rel/pkg/lib"
)

// Define your modules
const (
    ModuleCatalog   lib.Module = "catalog"
    ModuleInventory lib.Module = "inventory"
)

// Initialize default database
defaultDB, err := mongo.InitialiseMongoDB(ctx, mongo.MongoConfig{
    URI:      cfg.GetMongoURI(),
    Database: cfg.MongoDB.DB,
    Timeout:  time.Second * 10,
})

// Create multi-tenant wrapper for a module
catalogDB := mongo.NewMultiTenantMongoDB(ModuleCatalog)

// Use in repositories - automatically routes to correct tenant database
collection := catalogDB.GetDatabase(ctx).Collection("items")
```

### PostgreSQL with Multi-Tenant Support

```go
import (
    "github.com/xxhizors/rel/pkg/postgres"
    "github.com/xxhizors/rel/pkg/lib"
)

defaultDB, err := postgres.InitialisePostgresDB(ctx, postgres.PostgresConfig{
    Host:     config.GetEnv("POSTGRES_DB_HOST", "localhost"),
    Port:     config.GetEnv("POSTGRES_DB_PORT", "5432"),
    Name:     config.GetEnv("POSTGRES_DB_NAME", "app"),
    User:     config.GetEnv("POSTGRES_DB_USER", "postgres"),
    Password: config.GetEnv("POSTGRES_DB_PASSWORD", ""),
    Logging:  config.GetEnv("POSTGRES_DB_LOGGING", "false") == "true",
    SSL:      config.GetEnv("POSTGRES_DB_SSL", "false") == "true",
    Timeout:  time.Second * 10,
})

manager := postgres.GetMultiTenantDBManager()
manager.SetDefaultDatabase(defaultDB)

catalogDB := postgres.NewMultiTenantPostgresDB(ModuleCatalog)
err = catalogDB.Create(ctx, &Item{Name: "ring"})
```

### SQS Consumer

```go
import (
    consumers "github.com/xxhizors/rel/pkg/consumers/sqs"
    "github.com/xxhizors/rel/pkg/sqs"
)

// Create your message handler
type MyHandler struct{}

func (h *MyHandler) HandleMessages(ctx lib.CustomContext, messages []sqs.Message) ([]sqs.Message, lib.CustomError) {
    // Process messages
    return messages, lib.EmptyCustomError()
}

// Set up consumer manager
sqsClient := sqs.NewSQS(&sqs.SQSConfig{
    Region:   "us-east-1",
    Endpoint: "", // Use AWS default or LocalStack URL
})

manager := consumers.NewSQSConsumerManager(sqsClient)

// Register consumers with your queue URLs
manager.RegisterConsumer(consumers.SQSConsumerConfig{
    ID:              "my-consumer",
    QueueURL:        config.GetEnv("MY_QUEUE_URL", ""),
    Handler:         &MyHandler{},
    MaxMessages:     10,
    WaitTimeSeconds: 20,
})

// Start all consumers
manager.StartAll()
```

### Authentication Middleware

```go
import (
    "github.com/xxhizors/rel/pkg/auth"
    "github.com/xxhizors/rel/pkg/auth/keycloak"
)

// Create auth service
authService := keycloak.NewKCJWTAuth(cfg)

// Use middleware
r := gin.Default()
r.Use(auth.AuthMiddleware(authService))
```

### Tenant Middleware

```go
import "github.com/xxhizors/rel/pkg/tenant"

// Use with default config
r.Use(tenant.TenantMiddleware(tenant.DefaultTenantMiddlewareConfig()))

// Or customize
r.Use(tenant.TenantMiddleware(tenant.TenantMiddlewareConfig{
    PublicPaths:     []string{"/health", "/public"},
    DefaultTenantID: "default",
    RequireTenantID: true,
    ValidateTenant:  true,
    TenantHeader:    "X-Tenant-ID",
}))
```

### Distributed Locking

```go
import (
    "github.com/xxhizors/rel/pkg/lock"
    "github.com/xxhizors/rel/pkg/redis"
)

redisClient := redis.NewRedis(&redis.RedisConfig{
    Addr: "localhost:6379",
})

lockService := lock.NewRedisLockService(redisClient)

// Acquire lock
acquired, err := lockService.Lock(ctx, "my-resource", 30*time.Second)
if acquired {
    defer lockService.Unlock(ctx, "my-resource")
    // Do work
}
```

### Caching

```go
import "github.com/xxhizors/rel/pkg/cache"

cacheService := cache.NewRedisCacheService(redisClient)

// Set value
err := cacheService.Set(ctx, "key", "value", 5*time.Minute)

// Get value
value, err := cacheService.Get(ctx, "key")
```

### gRPC Client

```go
import (
    "context"
    "github.com/xxhizors/rel/pkg/grpc"
    morpheusv1 "github.com/giva-jewellery/protos-repository/client/morpheus/v1"
)

// Create a client with default configuration
config := grpc.DefaultGRPCClientConfig("localhost:50051")
client := grpc.NewClient(config)

// Connect to the server
ctx := context.Background()
if err := client.Connect(ctx); err != nil {
    // Handle error
    return
}
defer client.Close()

// Get the connection and create service clients
conn, err := client.GetConnection()
if err != nil {
    // Handle error
    return
}

// Use with generated proto clients
catalogClient := morpheusv1.NewCatalogServiceClient(conn)
response, err := catalogClient.GetCatalogItems(ctx, &morpheusv1.GetCatalogItemsRequest{
    Ids: []string{"1", "2"},
})

// Perform health check
if err := client.HealthCheck(ctx); err != nil {
    // Server is not healthy
    return
}

// Configure with TLS
tlsConfig := grpc.DefaultGRPCClientConfig("example.com:443").
    WithTLS(&grpc.TLSConfig{
        ServerName: "example.com",
    }).
    WithTimeout(15 * time.Second)

// Configure with custom options
customConfig := grpc.DefaultGRPCClientConfig("localhost:50051").
    WithMaxMsgSize(10 * 1024 * 1024). // 10MB
    WithLogging(true).
    WithCallTimeout(60 * time.Second).
    WithKeepAlive(&grpc.KeepAliveConfig{
        Time:                60 * time.Second,
        Timeout:             10 * time.Second,
        PermitWithoutStream: true,
    })

// Configure with retry and default headers
retryConfig := grpc.DefaultRetryConfig()
retryConfig.MaxRetries = 5

advancedConfig := grpc.DefaultGRPCClientConfig("localhost:50051").
    WithRetryConfig(retryConfig).
    WithDefaultHeaders(map[string]string{
        "authorization": "Bearer token123",
        "x-request-id":  "req-123",
    })

// Add per-request metadata
ctx = client.WithMetadata(ctx, map[string]string{
    "x-custom-header": "custom-value",
})

// Use timeout for calls
callCtx, cancel := client.WithTimeout(ctx)
defer cancel()
```

## Environment Variables

The library reads configuration from environment variables:

### Application

- `ENV` - Environment name (local, development, production)
- `SERVER_PORT` - Server port (default: 8080)
- `SERVER_HOST` - Server host (default: 0.0.0.0)
- `LOG_LEVEL` - Log level (default: info)
- `JWT_SECRET_KEY` - JWT secret key

### MongoDB

- `MONGO_URI` - MongoDB connection URI
- `MONGO_USERNAME`, `MONGO_PASSWORD`, `MONGO_HOST`, `MONGO_DB` - Alternative connection params

### PostgreSQL

- `POSTGRES_DB_HOST` - PostgreSQL host
- `POSTGRES_DB_PORT` - PostgreSQL port (default: 5432)
- `POSTGRES_DB_NAME` - Database name
- `POSTGRES_DB_USER` - Database user
- `POSTGRES_DB_PASSWORD` - Database password
- `POSTGRES_DB_LOGGING` - Enable GORM SQL logging (`true`/`false`)
- `POSTGRES_DB_SSL` - Require SSL (`true` → `sslmode=require`, otherwise `disable`)

### Redis

- `REDIS_HOST` - Redis host (default: localhost)
- `REDIS_PORT` - Redis port (default: 6379)
- `REDIS_PASSWORD` - Redis password
- `REDIS_DB` - Redis database number (default: 0)

### Keycloak

- `KEYCLOAK_URL` - Keycloak server URL (default: http://localhost:8080)
- `KEYCLOAK_REALM` - Keycloak realm
- `KEYCLOAK_CLIENT_ID`, `KEYCLOAK_CLIENT_SECRET` - Client credentials
- `KEYCLOAK_REALM_KEY` - Realm public key
- `KEYCLOAK_ADMIN_USERNAME`, `KEYCLOAK_ADMIN_PASSWORD` - Admin credentials

### AWS

- `SQS_ENABLED` - Enable SQS (true/false)
- `SQS_REGION` - AWS region
- `SQS_ENDPOINT` - Custom endpoint (for LocalStack)
- `S3_REGION`, `S3_BUCKET`, `S3_ENDPOINT_URL` - S3 configuration

### Firebase

- `FIREBASE_API_URL` - Firebase API URL
- `FIREBASE_API_KEY` - Firebase API key

### OpenTelemetry

- `OTEL_EXPORTER_OTLP_ENDPOINT` - OTLP endpoint (default: localhost:4317)

### OPA (Open Policy Agent)

- `OPA_URL` - OPA server URL

### Multi-Tenant Database

- `{TENANT_ID}_TENANT_DATABASE_CONFIG` - JSON config for tenant databases
  - Example: `MY_TENANT_TENANT_DATABASE_CONFIG='{"uri":"mongodb://...","database":"my_db"}'`

## Development

### Makefile Commands

```bash
# Run all checks (format, vet, lint, test)
make all

# Run tests
make test

# Run tests with coverage
make test-coverage

# Run linter
make lint

# Format code
make fmt

# Tidy dependencies
make tidy

# See all available commands
make help
```

### Running Tests

```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run integration tests (requires LocalStack or real services)
go test -tags=slow ./...
```

## Publishing / Using This Library

### For Library Consumers

To use this library in your Go project:

```bash
go get github.com/giva-jewellery/go-commons
```

Then import the packages you need:

```go
import (
    "github.com/xxhizors/rel/pkg/mongo"
    "github.com/xxhizors/rel/pkg/redis"
    "github.com/xxhizors/rel/pkg/lib"
)
```

### For Library Maintainers

1. **Push to GitHub**: Ensure the repository is pushed to `github.com/giva-jewellery/go-commons`

2. **Tag a Release**: Use semantic versioning

   ```bash
   git tag v1.0.0
   git push origin v1.0.0
   ```

3. **Go Proxy**: The Go module proxy will automatically cache your module when someone first requests it

4. **Updating**: When you make changes, tag a new version and consumers can update with:
   ```bash
   go get github.com/giva-jewellery/go-commons@latest
   ```

### Private Repository

If this is a private repository, consumers need to configure Go to access it:

```bash
# Option 1: Use GOPRIVATE
export GOPRIVATE=github.com/giva-jewellery/*

# Option 2: Configure git to use SSH
git config --global url."git@github.com:".insteadOf "https://github.com/"
```

## License

MIT
