package mongo

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"rel/pkg/log"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	tracer = otel.Tracer("mongodb")
)

const DUPLICATE_KEY_ERROR = "duplicate key"

type MongoConfig struct {
	URI      string
	Database string
	Timeout  time.Duration
}

type MongoDB struct {
	client   *mongo.Client
	database *mongo.Database
	timeout  time.Duration
}

var ErrNoDocuments = mongo.ErrNoDocuments

// NewMongoDB creates a new MongoDB instance
func InitialiseMongoDB(ctx context.Context, config MongoConfig) (*MongoDB, error) {
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(config.URI))
	if err != nil {
		return nil, err
	}

	// Ping the database
	err = client.Ping(ctx, nil)
	if err != nil {
		return nil, err
	}

	db := client.Database(config.Database)
	log.InfoWithContext(ctx, "MongoDB successfully initialized")
	return &MongoDB{
		client:   client,
		database: db,
		timeout:  config.Timeout,
	}, nil
}

func (m *MongoDB) PerformTransaction(ctx context.Context, callback func(ctx context.Context) (string, error)) (string, error) {
	ctx, span := tracer.Start(ctx, "MongoDB.PerformTransaction",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "transaction"),
			attribute.String("db.name", m.database.Name()),
		))
	defer span.End()

	session, err := m.client.StartSession()
	if err != nil {
		return "", err
	}
	defer session.EndSession(ctx)

	id, err := session.WithTransaction(ctx, func(sessCtx mongo.SessionContext) (interface{}, error) {
		id, err := callback(sessCtx)
		if err != nil {
			return nil, err // Propagate the error
		}
		return id, nil
	}, options.Transaction())

	if err != nil {
		return "", err
	}

	// Convert id to string
	switch v := id.(type) {
	case string:
		return v, nil // Already a string
	case primitive.ObjectID:
		return v.Hex(), nil // Convert ObjectID to string
	default:
		return "", errors.New("unsupported ID type")
	}
}

// Create inserts a new document
func (m *MongoDB) Create(ctx context.Context, collection string, document interface{}) (string, error) {
	ctx, span := tracer.Start(ctx, "MongoDB.Create",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "insert"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
		))
	defer span.End()
	result, err := m.database.Collection(collection).InsertOne(ctx, document)
	if err != nil {
		if writeErr, ok := err.(mongo.WriteException); ok {
			for _, writeError := range writeErr.WriteErrors {
				if writeError.Code == 11000 {
					return "", errors.New(DUPLICATE_KEY_ERROR)
				}
			}
		}
		span.RecordError(err)
		return "", err
	}

	// Convert InsertedID to a string
	insertedID, ok := result.InsertedID.(primitive.ObjectID)
	if !ok {
		return "", errors.New("failed to convert inserted ID to ObjectID")
	}

	return insertedID.Hex(), nil
}

// Create inserts a new document
func (m *MongoDB) CreateMany(ctx context.Context, collection string, documents []interface{}) ([]string, error) {
	ctx, span := tracer.Start(ctx, "MongoDB.CreateMany",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "insert_many"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.Int("db.documents_count", len(documents)),
		))
	defer span.End()

	result, err := m.database.Collection(collection).InsertMany(ctx, documents)

	if err != nil {
		if writeErr, ok := err.(mongo.BulkWriteException); ok {
			for _, writeError := range writeErr.WriteErrors {
				if writeError.Code == 11000 {
					log.ErrorWithContext(ctx, writeErr.Error())
					return []string{}, errors.New(DUPLICATE_KEY_ERROR)
				}
			}
		}
		span.RecordError(err)
		return []string{}, err
	}

	var response []string
	for _, id := range result.InsertedIDs {
		// Convert InsertedID to a string
		insertedID, ok := id.(primitive.ObjectID)
		if !ok {
			return nil, errors.New("failed to convert inserted ID to ObjectID")
		}
		response = append(response, insertedID.Hex())
	}

	return response, nil
}

// Read retrieves a document by ID
func (m *MongoDB) ReadUsingMongoID(ctx context.Context, collection string, id string, result interface{}) error {
	ctx, span := tracer.Start(ctx, "MongoDB.ReadUsingMongoID",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "find_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	// Convert the string ID to a primitive.ObjectID
	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.New("invalid ObjectID format")
	}

	// Use the ObjectID in the filter
	filter := bson.M{"_id": objectID}
	err = m.database.Collection(collection).FindOne(ctx, filter).Decode(result)
	if err != nil {
		return err
	}
	return nil
}

// Read retrieves a document by user defined ID
func (m *MongoDB) Read(ctx context.Context, collection string, id string, result interface{}) error {
	ctx, span := tracer.Start(ctx, "MongoDB.Read",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "find_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	filter := bson.M{"id": id}
	err := m.database.Collection(collection).FindOne(ctx, filter).Decode(result)
	if err != nil {
		return err
	}
	if result == nil {
		return mongo.ErrNoDocuments
	}
	return nil
}

// Update modifies an existing document
func (m *MongoDB) Update(ctx context.Context, collection string, id string, update interface{}) error {
	ctx, span := tracer.Start(ctx, "MongoDB.Update",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "update_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	// Convert the string ID to a primitive.ObjectID
	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.New("invalid ObjectID format")
	}

	filter := bson.M{"_id": objectID}
	updateDoc := bson.M{"$set": update}

	result, err := m.database.Collection(collection).UpdateOne(ctx, filter, updateDoc)
	if err != nil {
		return err
	}

	if result.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}

	return nil
}

// Upsert creates or updates a document by user defined ID in a single round trip
func (m *MongoDB) Upsert(ctx context.Context, collection string, id string, document interface{}) error {
	ctx, span := tracer.Start(ctx, "MongoDB.Upsert",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "update_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	filter := bson.M{"id": id}
	update := bson.M{"$set": document}

	_, err := m.database.Collection(collection).UpdateOne(ctx, filter, update, options.Update().SetUpsert(true))
	if err != nil {
		span.RecordError(err)
		return err
	}

	return nil
}

// Delete removes a document
func (m *MongoDB) Delete(ctx context.Context, collection string, id string) error {
	ctx, span := tracer.Start(ctx, "MongoDB.Delete",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "delete_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	objectID, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return errors.New("invalid ObjectID format")
	}

	filter := bson.M{"_id": objectID}
	result, err := m.database.Collection(collection).DeleteOne(ctx, filter)
	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}

	return nil
}

// DeleteByID removes a document by user defined ID (the "id" field, as used by
// Read and Upsert). Returns ErrNoDocuments if nothing matched.
func (m *MongoDB) DeleteByID(ctx context.Context, collection string, id string) error {
	ctx, span := tracer.Start(ctx, "MongoDB.DeleteByID",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "delete_one"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_id", id),
		))
	defer span.End()

	result, err := m.database.Collection(collection).DeleteOne(ctx, bson.M{"id": id})
	if err != nil {
		span.RecordError(err)
		return err
	}
	if result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// List retrieves multiple documents based on a filter
func (m *MongoDB) List(ctx context.Context, collection string, filter interface{}, results interface{}, opts ...*options.FindOptions) error {
	ctx, span := tracer.Start(ctx, "MongoDB.List",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "find"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
		))
	defer span.End()

	cursor, err := m.database.Collection(collection).Find(ctx, filter, opts...)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := cursor.Close(ctx); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close cursor", zap.Error(closeErr))
		}
	}()

	if err = cursor.All(ctx, results); err != nil {
		return err
	}

	return nil
}

// ListWithPagination retrieves multiple documents with pagination support
// When groupByField is provided, it will return unique values grouped by that field
func (m *MongoDB) ListWithPagination(ctx context.Context, collection string, filter interface{}, results interface{}, pageNumber, pageSize int64, groupByField string, opts ...*options.FindOptions) (total int64, totalPages int64, err error) {
	operationType := "find_with_pagination"
	if groupByField != "" {
		operationType = "aggregate_with_pagination_and_groupby"
	}

	ctx, span := tracer.Start(ctx, "MongoDB.ListWithPagination",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", operationType),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.Int64("db.page_number", pageNumber),
			attribute.Int64("db.page_size", pageSize),
			attribute.String("db.group_by_field", groupByField),
		))
	defer span.End()

	if pageNumber < 1 {
		return 0, 0, errors.New("page number must be greater than 0")
	}
	if pageSize < 1 {
		return 0, 0, errors.New("page size must be greater than 0")
	}

	// If groupByField is provided, use aggregation pipeline
	if groupByField != "" {
		return m.listWithPaginationAndGroupBy(ctx, collection, filter, results, pageNumber, pageSize, groupByField, opts...)
	}

	// Calculate skip value based on page number and size
	skip := (pageNumber - 1) * pageSize

	// Extract sort from options if provided
	var existingSort interface{}
	if len(opts) > 0 {
		for _, opt := range opts {
			if opt != nil && opt.Sort != nil {
				existingSort = opt.Sort
				break // Use first non-nil sort
			}
		}
	}

	// Ensure stable sorting by adding _id as secondary sort if not already present
	// This prevents duplicate items across pages when data changes or no sort is specified
	// Use bson.D (ordered) instead of bson.M for sort to preserve sort order
	var finalSort bson.D
	if existingSort == nil {
		// No sort specified, use _id for stability
		finalSort = bson.D{{Key: "_id", Value: 1}}
	} else {
		// Convert existing sort to bson.D and add _id if not present
		hasID := false

		// Handle bson.D (preserve order)
		if sortD, ok := existingSort.(bson.D); ok {
			finalSort = make(bson.D, 0, len(sortD)+1)
			for _, elem := range sortD {
				if elem.Key == "_id" {
					hasID = true
				}
				finalSort = append(finalSort, elem)
			}
		} else if sortMap, ok := existingSort.(bson.M); ok {
			// Handle bson.M (convert to ordered bson.D)
			// Note: bson.M iteration order is not guaranteed in Go, but we preserve
			// whatever order we get from iteration
			finalSort = make(bson.D, 0, len(sortMap)+1)
			for k, v := range sortMap {
				if k == "_id" {
					hasID = true
				}
				finalSort = append(finalSort, bson.E{Key: k, Value: v})
			}
		} else {
			// For other types, fallback to _id only
			finalSort = bson.D{{Key: "_id", Value: 1}}
			hasID = true
		}

		// Add _id as secondary sort if not already present
		if !hasID {
			finalSort = append(finalSort, bson.E{Key: "_id", Value: 1})
		}
	}

	// Create pagination options with stable sort
	paginationOpts := options.Find()
	paginationOpts.SetSkip(skip)
	paginationOpts.SetLimit(pageSize)
	paginationOpts.SetSort(finalSort)

	// Merge other options (projection, etc.) while preserving skip/limit/sort
	if len(opts) > 0 {
		for _, opt := range opts {
			if opt != nil {
				// Only set projection if provided (sort already handled above)
				if opt.Projection != nil {
					paginationOpts.SetProjection(opt.Projection)
				}
			}
		}
	}

	// Get total count
	total, err = m.database.Collection(collection).CountDocuments(ctx, filter)
	if err != nil {
		return 0, 0, err
	}

	// Calculate total pages
	totalPages = (total + pageSize - 1) / pageSize

	// Execute the find query
	cursor, err := m.database.Collection(collection).Find(ctx, filter, paginationOpts)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if closeErr := cursor.Close(ctx); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close cursor", zap.Error(closeErr))
		}
	}()

	// Decode results into the provided slice
	if err = cursor.All(ctx, results); err != nil {
		return 0, 0, err
	}

	return total, totalPages, nil
}

// listWithPaginationAndGroupBy handles pagination with group by using aggregation pipeline
func (m *MongoDB) listWithPaginationAndGroupBy(ctx context.Context, collection string, filter interface{}, results interface{}, pageNumber, pageSize int64, groupByField string, opts ...*options.FindOptions) (total int64, totalPages int64, err error) {
	// Calculate skip value based on page number and size
	skip := (pageNumber - 1) * pageSize

	// Build aggregation pipeline for getting grouped results
	pipeline := []any{}

	// Add match stage if filter is provided
	if filter != nil {
		pipeline = append(pipeline, bson.M{"$match": filter})
	}

	// Add group stage to get unique values by the specified field
	groupStage := bson.M{
		"$group": bson.M{
			"_id": "$" + groupByField,
		},
	}
	pipeline = append(pipeline, groupStage)

	// Project to rename _id back to the original field name
	projectStage := bson.M{
		"$project": bson.M{
			"_id":        0,      // Remove the _id field
			groupByField: "$_id", // Rename _id back to the original field name
		},
	}
	pipeline = append(pipeline, projectStage)

	// Add sort stage if specified in options
	if len(opts) > 0 {
		for _, opt := range opts {
			if opt != nil && opt.Sort != nil {
				// Modify sort to work with grouped results
				sortStage := bson.M{"$sort": opt.Sort}
				pipeline = append(pipeline, sortStage)
			}
		}
	}

	// Get total count of unique groups
	countPipeline := append(pipeline, bson.M{"$count": "total"})
	countCursor, err := m.database.Collection(collection).Aggregate(ctx, countPipeline)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if closeErr := countCursor.Close(ctx); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close count cursor", zap.Error(closeErr))
		}
	}()

	var countResult []bson.M
	if err = countCursor.All(ctx, &countResult); err != nil {
		return 0, 0, err
	}

	if len(countResult) > 0 {
		if totalFloat, ok := countResult[0]["total"].(int32); ok {
			total = int64(totalFloat)
		} else if totalFloat, ok := countResult[0]["total"].(int64); ok {
			total = totalFloat
		}
	}

	// Calculate total pages
	totalPages = (total + pageSize - 1) / pageSize

	// Add pagination to the main pipeline
	pipeline = append(pipeline, bson.M{"$skip": skip})
	pipeline = append(pipeline, bson.M{"$limit": pageSize})

	// Execute the aggregation pipeline
	cursor, err := m.database.Collection(collection).Aggregate(ctx, pipeline)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if closeErr := cursor.Close(ctx); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close cursor", zap.Error(closeErr))
		}
	}()

	// Decode results into the provided slice
	if err = cursor.All(ctx, results); err != nil {
		return 0, 0, err
	}

	return total, totalPages, nil
}

// IncrementAndGet atomically increments a counter for a given key in a collection and returns the new value.
func (m *MongoDB) IncrementAndGet(ctx context.Context, collection string, key string) (int64, error) {
	ctx, span := tracer.Start(ctx, "MongoDB.IncrementAndGet",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "find_one_and_update"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.String("db.document_key", key),
		))
	defer span.End()

	filter := bson.M{"_id": key}
	update := bson.M{"$inc": bson.M{"seq": 1}}
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)

	var result struct {
		Seq int64 `bson:"seq"`
	}

	err := m.database.Collection(collection).FindOneAndUpdate(ctx, filter, update, opts).Decode(&result)
	if err != nil {
		return 0, err
	}

	return result.Seq, nil
}

func (m *MongoDB) EnsureUniqueIndex(ctx context.Context, collection string, fields ...string) error {
	ctx, span := tracer.Start(ctx, "MongoDB.EnsureUniqueIndex",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "create_index"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
		))
	defer span.End()

	keys := bson.D{}
	for _, field := range fields {
		keys = append(keys, bson.E{Key: field, Value: 1})
	}

	indexModel := mongo.IndexModel{
		Keys:    keys,
		Options: options.Index().SetUnique(true),
	}

	if _, err := m.database.Collection(collection).Indexes().CreateOne(ctx, indexModel); err != nil {
		span.RecordError(err)
		return err
	}
	return nil
}

// Close disconnects from MongoDB
func (m *MongoDB) Close(ctx context.Context) error {
	if err := m.client.Disconnect(ctx); err != nil {
		return err
	}
	return nil
}

func (m *MongoDB) DropCollections(ctx context.Context) error {
	collections, err := m.database.ListCollectionNames(ctx, bson.M{})
	if err != nil {
		return err
	}

	for _, collection := range collections {
		err := m.database.Collection(collection).Drop(ctx)
		if err != nil {
			return err
		}
	}

	return nil
}

// Aggregate executes an aggregation pipeline on a collection
func (m *MongoDB) Aggregate(ctx context.Context, collection string, pipeline []any) ([]map[string]any, error) {
	ctx, span := tracer.Start(ctx, "MongoDB.Aggregate",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "mongodb"),
			attribute.String("db.operation", "aggregate"),
			attribute.String("db.name", m.database.Name()),
			attribute.String("db.collection", collection),
			attribute.Int("db.pipeline_stages", len(pipeline)),
		))
	defer span.End()

	cursor, err := m.database.Collection(collection).Aggregate(ctx, pipeline)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}

	defer func() {
		if closeErr := cursor.Close(ctx); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close cursor", zap.Error(closeErr))
		}
	}()

	var results []map[string]any
	if err := cursor.All(ctx, &results); err != nil {
		span.RecordError(err)
		return nil, err
	}

	span.SetAttributes(attribute.Int("db.results_count", len(results)))
	return results, nil
}
