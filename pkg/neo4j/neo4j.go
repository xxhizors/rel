// Package neo4j is a thin wrapper around the official Neo4j Go driver: one
// place to configure and open the driver, and to run Cypher in read or write
// transactions.
package neo4j

import (
	"context"
	"fmt"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"

	"rel/pkg/log"
)

type Neo4jConfig struct {
	URI      string // e.g. bolt://localhost:7687
	Username string
	Password string
	Database string // empty means the server's default database
}

// Record is one row of a query result.
type Record = neo4j.Record

// BaseNeo4j runs Cypher against a Neo4j database.
type BaseNeo4j interface {
	// Write runs query in a write transaction and returns its records.
	Write(ctx context.Context, query string, params map[string]any) ([]*Record, error)
	// Read runs query in a read transaction and returns its records.
	Read(ctx context.Context, query string, params map[string]any) ([]*Record, error)
	// WriteMany runs every query in one write transaction, in order.
	WriteMany(ctx context.Context, queries []*Query) error
	Close(ctx context.Context) error
}

// Query is one Cypher statement with its parameters.
type Query struct {
	Cypher string
	Params map[string]any
}

type Neo4j struct {
	driver   neo4j.DriverWithContext
	database string
}

var _ BaseNeo4j = (*Neo4j)(nil)

// InitialiseNeo4j opens a driver and checks the server is reachable.
func InitialiseNeo4j(ctx context.Context, cfg *Neo4jConfig) (*Neo4j, error) {
	driver, err := neo4j.NewDriverWithContext(cfg.URI, neo4j.BasicAuth(cfg.Username, cfg.Password, ""))
	if err != nil {
		return nil, fmt.Errorf("create neo4j driver: %w", err)
	}
	if err := driver.VerifyConnectivity(ctx); err != nil {
		_ = driver.Close(ctx)
		return nil, fmt.Errorf("connect to neo4j at %s: %w", cfg.URI, err)
	}
	log.InfoWithContext(ctx, "Neo4j successfully initialized")
	return &Neo4j{driver: driver, database: cfg.Database}, nil
}

func (n *Neo4j) session(ctx context.Context, mode neo4j.AccessMode) neo4j.SessionWithContext {
	return n.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: mode, DatabaseName: n.database})
}

func (n *Neo4j) Write(ctx context.Context, query string, params map[string]any) ([]*Record, error) {
	s := n.session(ctx, neo4j.AccessModeWrite)
	defer s.Close(ctx)
	out, err := s.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		return collect(ctx, tx, query, params)
	})
	if err != nil {
		return nil, err
	}
	return out.([]*Record), nil
}

func (n *Neo4j) Read(ctx context.Context, query string, params map[string]any) ([]*Record, error) {
	s := n.session(ctx, neo4j.AccessModeRead)
	defer s.Close(ctx)
	out, err := s.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		return collect(ctx, tx, query, params)
	})
	if err != nil {
		return nil, err
	}
	return out.([]*Record), nil
}

func (n *Neo4j) WriteMany(ctx context.Context, queries []*Query) error {
	s := n.session(ctx, neo4j.AccessModeWrite)
	defer s.Close(ctx)
	_, err := s.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		for _, q := range queries {
			if _, err := collect(ctx, tx, q.Cypher, q.Params); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
	return err
}

func (n *Neo4j) Close(ctx context.Context) error {
	return n.driver.Close(ctx)
}

func collect(ctx context.Context, tx neo4j.ManagedTransaction, query string, params map[string]any) ([]*Record, error) {
	res, err := tx.Run(ctx, query, params)
	if err != nil {
		return nil, err
	}
	return res.Collect(ctx)
}
