package main

import (
	"os"
	"strings"
	"time"
)

// Config is read from the environment only. Defaults match docker-compose.yml.
type Config struct {
	GRPCAddress string

	// The gateway serves the apps over Connect (HTTP) and reads Knowledge
	// through its gRPC API.
	GatewayAddress        string
	GatewayAllowedOrigins []string
	// HomePinnedTracks are track titles shown first on the home screen.
	HomePinnedTracks []string

	MongoURI      string
	MongoDatabase string

	Neo4jURI      string
	Neo4jUser     string
	Neo4jPassword string

	S3Endpoint string // empty means AWS
	// S3PublicEndpoint is the same storage at the address readers' browsers
	// reach (a CDN, or a tunnel locally); media download URLs are signed for
	// it. Empty means S3Endpoint.
	S3PublicEndpoint string
	S3Region         string
	S3Bucket         string

	Timeout time.Duration
}

func LoadConfig() *Config {
	return &Config{
		GRPCAddress:    env("REL_GRPC_ADDRESS", ":9090"),
		GatewayAddress: env("REL_GATEWAY_ADDRESS", ":8080"),
		// Comma-separated origins allowed to call the gateway from a browser.
		GatewayAllowedOrigins: strings.Split(env("REL_GATEWAY_ALLOWED_ORIGINS", "http://localhost:3000"), ","),
		// Comma-separated track titles pinned to the top of home, in order.
		HomePinnedTracks: strings.Split(env("REL_HOME_PINNED_TRACKS", "What is REL?,News"), ","),
		MongoURI:         env("REL_MONGO_URI", "mongodb://localhost:27017/?replicaSet=rs0&directConnection=true"),
		MongoDatabase:    env("REL_MONGO_DATABASE", "rel"),
		Neo4jURI:         env("REL_NEO4J_URI", "bolt://localhost:7687"),
		Neo4jUser:        env("REL_NEO4J_USER", "neo4j"),
		Neo4jPassword:    env("REL_NEO4J_PASSWORD", "relpassword"),
		S3Endpoint:       env("REL_S3_ENDPOINT", "http://localhost:8333"),
		S3PublicEndpoint: os.Getenv("REL_S3_PUBLIC_ENDPOINT"),
		S3Region:         env("REL_S3_REGION", "us-east-1"),
		S3Bucket:         env("REL_S3_BUCKET", "rel-media"),
		Timeout:          10 * time.Second,
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
