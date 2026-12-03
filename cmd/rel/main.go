// Command rel runs every REL service in one process (the modular monolith).
// It serves Knowledge (wired to MongoDB as source of truth, Neo4j for the
// published graph and S3 for media files), Research (readers' questions) and
// Learning (what each reader has read) over gRPC, and the gateway (BFF) over
// Connect for the apps. The gateway reads the services through their gRPC
// APIs, as it will once they are deployed separately.
//
// Wiring order: datastores → repositories → services → handlers → gateway.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"

	pb "rel/contracts/gen/go/rel/knowledge/v1"
	learningpb "rel/contracts/gen/go/rel/learning/v1"
	researchpb "rel/contracts/gen/go/rel/research/v1"
	gatewayhandler "rel/gateway/handler"
	gatewayservice "rel/gateway/service"
	"rel/knowledge/handler"
	"rel/knowledge/repository"
	"rel/knowledge/service"
	learninghandler "rel/learning/handler"
	learningrepo "rel/learning/repository"
	learningservice "rel/learning/service"
	grpcpkg "rel/pkg/grpc"
	"rel/pkg/lib"
	"rel/pkg/log"
	"rel/pkg/mongo"
	"rel/pkg/neo4j"
	"rel/pkg/s3"
	researchhandler "rel/research/handler"
	researchrepo "rel/research/repository"
	researchservice "rel/research/service"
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

	files := repository.NewS3MediaFileStore(s3Client, time.Now)
	if cfg.S3PublicEndpoint != "" {
		public, err := s3.NewS3Service(s3.S3Config{Region: cfg.S3Region, Bucket: cfg.S3Bucket, EndpointURL: cfg.S3PublicEndpoint})
		if err != nil {
			return fmt.Errorf("s3 public endpoint: %w", err)
		}
		files = files.WithPublicClient(public)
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
		Audio:     repository.NewMongoCardAudioRepository(mongoDB),
		Files:     files,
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
		Audio:      service.NewAudioService(deps),
		Cards:      service.NewCardService(deps),
		Decks:      service.NewDeckService(deps),
		Tracks:     service.NewTrackService(deps),
		Relations:  service.NewRelationService(deps),
		Publishing: service.NewPublishingService(deps),
		Reading:    service.NewReadingService(deps),
	})

	server := grpcpkg.NewServer(&grpcpkg.GRPCConfig{Address: cfg.GRPCAddress})
	server.RegisterService(&pb.KnowledgeService_ServiceDesc, knowledge)

	// Research: readers' questions, stored in the same database.
	if err := researchrepo.EnsureIndexes(ctx, mongoDB); err != nil {
		return fmt.Errorf("research indexes: %w", err)
	}
	questions := researchservice.NewQuestionService(researchrepo.NewMongoQuestionRepository(mongoDB), time.Now, service.DefaultIDs)
	server.RegisterService(&researchpb.ResearchService_ServiceDesc, researchhandler.NewResearchHandler(questions))
	// Learning: what each reader has read, in the same database.
	if err := learningrepo.EnsureIndexes(ctx, mongoDB); err != nil {
		return fmt.Errorf("learning indexes: %w", err)
	}
	progress := learningservice.NewProgressService(learningrepo.NewMongoDeckSessionRepository(mongoDB), time.Now, service.DefaultIDs)
	server.RegisterService(&learningpb.LearningService_ServiceDesc, learninghandler.NewLearningHandler(progress))
	// Reflection lets tools such as grpcurl list and call the RPCs.
	reflection.Register(server.GetServer())

	errs := make(chan error, 2)
	go func() { errs <- server.Start() }()

	// Gateway.
	conn, err := grpc.NewClient(dialTarget(cfg.GRPCAddress), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("gateway: knowledge client: %w", err)
	}
	defer conn.Close()
	learning := learningpb.NewLearningServiceClient(conn)
	reader := gatewayhandler.NewReaderHandler(
		gatewayservice.NewScreenService(pb.NewKnowledgeServiceClient(conn)).WithPinnedTracks(cfg.HomePinnedTracks).WithLearning(learning),
		gatewayservice.NewQuestionService(researchpb.NewResearchServiceClient(conn)),
		gatewayservice.NewProgressService(learning),
	)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true) // gRPC clients and HTTP/2 without TLS locally
	gateway := &http.Server{
		Addr:              cfg.GatewayAddress,
		Handler:           gatewayhandler.NewHTTPHandler(reader, cfg.GatewayAllowedOrigins),
		Protocols:         protocols,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.InfoWithContext(context.Background(), "gateway listening", zap.String("address", cfg.GatewayAddress))
		if err := gateway.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errs <- fmt.Errorf("gateway: %w", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errs:
		return err
	case <-stop:
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = gateway.Shutdown(shutdown)
		server.Stop()
		return nil
	}
}

// dialTarget turns a listen address such as ":9090" into one to dial.
func dialTarget(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil || host == "" || host == "0.0.0.0" || host == "::" {
		return net.JoinHostPort("localhost", port)
	}
	return listen
}
