// Command rel runs every REL service in one process (the modular monolith). For now it serves
// the knowledge service over gRPC, wired to MongoDB (source of truth), Neo4j
// (published graph) and S3 (media files).
//
// Wiring order: datastores → repositories → services → handlers.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/reflection"

	pb "rel/contracts/gen/go/rel/knowledge/v1"
	"rel/knowledge/handler"
	"rel/knowledge/repository"
	"rel/knowledge/service"
	grpcpkg "rel/pkg/grpc"
	"rel/pkg/lib"
	"rel/pkg/log"
	"rel/pkg/mongo"
	"rel/pkg/neo4j"
	"rel/pkg/s3"
)

func main() {
	log.InitialiseLogger()
	if err := run(); err != nil {
		log.ErrorWithContext(context.Background(), "rel stopped", zap.Error(err))
		os.Exit(1)
	}
}

func run() error {
	cfg := LoadConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cctx := lib.NewCustomContext(ctx)

	// Datastores.
	mongoDB, err := mongo.InitialiseMongoDB(ctx, mongo.MongoConfig{URI: cfg.MongoURI, Database: cfg.MongoDatabase, Timeout: cfg.Timeout})
	if err != nil {
		return fmt.Errorf("mongodb: %w", err)
	}
	defer mongoDB.Close(context.Background())
	if cerr := repository.EnsureIndexes(cctx, mongoDB); cerr.IsNotEmpty() {
		return fmt.Errorf("mongodb indexes: %w", cerr.Error)
	}

	graphDB, err := neo4j.InitialiseNeo4j(ctx, &neo4j.Neo4jConfig{URI: cfg.Neo4jURI, Username: cfg.Neo4jUser, Password: cfg.Neo4jPassword})
	if err != nil {
		return fmt.Errorf("neo4j: %w", err)
	}
	defer graphDB.Close(context.Background())

	s3Client, err := s3.NewS3Service(s3.S3Config{Region: cfg.S3Region, Bucket: cfg.S3Bucket, EndpointURL: cfg.S3Endpoint})
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}

	// Repositories.
	graph := repository.NewNeo4jGraphRepository(graphDB)
	if cerr := graph.EnsureSchema(cctx); cerr.IsNotEmpty() {
		return fmt.Errorf("neo4j schema: %w", cerr.Error)
	}
	deps := &service.Deps{
		Cards:     repository.NewMongoCardRepository(mongoDB),
		Decks:     repository.NewMongoDeckRepository(mongoDB),
		Tracks:    repository.NewMongoTrackRepository(mongoDB),
		Relations: repository.NewMongoRelationRepository(mongoDB),
		Tags:      repository.NewMongoTagRepository(mongoDB),
		Assets:    repository.NewMongoMediaAssetRepository(mongoDB),
		Files:     repository.NewS3MediaFileStore(s3Client, time.Now),
		Graph:     graph,
		Tx:        repository.NewMongoTransactionManager(mongoDB),
		Events:    LogEventPublisher{},
		Now:       service.DefaultClock,
		NewID:     service.DefaultIDs,
	}

	// Services and handlers.
	knowledge := handler.NewKnowledgeHandler(&handler.Services{
		Tags:       service.NewTagService(deps),
		Assets:     service.NewAssetService(deps),
		Cards:      service.NewCardService(deps),
		Decks:      service.NewDeckService(deps),
		Tracks:     service.NewTrackService(deps),
		Relations:  service.NewRelationService(deps),
		Publishing: service.NewPublishingService(deps),
		Reading:    service.NewReadingService(deps),
	})

	server := grpcpkg.NewServer(&grpcpkg.GRPCConfig{Address: cfg.GRPCAddress})
	server.RegisterService(&pb.KnowledgeService_ServiceDesc, knowledge)
	// Reflection lets tools such as grpcurl list and call the RPCs.
	reflection.Register(server.GetServer())

	errs := make(chan error, 1)
	go func() { errs <- server.Start() }()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errs:
		return err
	case <-stop:
		server.Stop()
		return nil
	}
}
