package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/xxhizors/rel/pkg/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var (
	tracer                = otel.Tracer("postgres")
	_      BasePostgresDB = (*PostgresDB)(nil)
)

// ErrRecordNotFound is returned when a requested record does not exist.
var ErrRecordNotFound = gorm.ErrRecordNotFound

// PostgresConfig holds PostgreSQL connection settings.
// Typical env mapping:
//
//	POSTGRES_DB_HOST, POSTGRES_DB_PORT, POSTGRES_DB_NAME, POSTGRES_DB_USER, POSTGRES_DB_PASSWORD, POSTGRES_DB_LOGGING, POSTGRES_DB_SSL
type PostgresConfig struct {
	Host     string
	Port     string
	Name     string
	User     string
	Password string
	Logging  bool
	SSL      bool
	Timeout  time.Duration
}

// DSN builds a PostgreSQL connection string from the config.
// Values are quoted/escaped per libpq keyword/value rules so passwords and
// usernames containing spaces, single quotes, or backslashes remain valid.
func (c PostgresConfig) DSN() string {
	sslMode := "disable"
	if c.SSL {
		sslMode = "require"
	}
	port := c.Port
	if port == "" {
		port = "5432"
	}
	return fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=UTC",
		quoteLibpqValue(c.Host),
		quoteLibpqValue(c.User),
		quoteLibpqValue(c.Password),
		quoteLibpqValue(c.Name),
		quoteLibpqValue(port),
		quoteLibpqValue(sslMode),
	)
}

// quoteLibpqValue quotes a libpq keyword/value connection parameter when needed.
// Per libpq: values with whitespace must be single-quoted; within quotes,
// single quotes and backslashes are escaped with a backslash.
func quoteLibpqValue(v string) string {
	needsQuote := v == ""
	if !needsQuote {
		for _, r := range v {
			if r <= ' ' || r == '\'' || r == '\\' || r == '=' {
				needsQuote = true
				break
			}
		}
	}
	if !needsQuote {
		return v
	}

	var b strings.Builder
	b.Grow(len(v) + 2)
	b.WriteByte('\'')
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\', '\'':
			b.WriteByte('\\')
			fallthrough
		default:
			b.WriteByte(v[i])
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// PostgresDB wraps a GORM database connection with tracing helpers.
type PostgresDB struct {
	db      *gorm.DB
	timeout time.Duration
	name    string
}

// InitialisePostgresDB creates a new PostgreSQL connection and verifies connectivity.
func InitialisePostgresDB(ctx context.Context, config PostgresConfig) (*PostgresDB, error) {
	if config.Host == "" {
		return nil, errors.New("postgres host is required")
	}
	if config.Name == "" {
		return nil, errors.New("postgres database name is required")
	}
	if config.User == "" {
		return nil, errors.New("postgres user is required")
	}
	if config.Timeout == 0 {
		config.Timeout = time.Second * 10
	}

	logLevel := gormlogger.Silent
	if config.Logging {
		logLevel = gormlogger.Info
	}

	db, err := gorm.Open(postgres.Open(config.DSN()), &gorm.Config{
		Logger: gormlogger.Default.LogMode(logLevel),
		NowFunc: func() time.Time {
			return time.Now().UTC()
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to postgres: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(time.Hour)

	pingCtx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()

	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to ping postgres: %w", err)
	}

	log.InfoWithContext(ctx, "PostgreSQL successfully initialized")
	return &PostgresDB{
		db:      db,
		timeout: config.Timeout,
		name:    config.Name,
	}, nil
}

// GetDB returns a GORM session bound to the given context.
func (p *PostgresDB) GetDB(ctx context.Context) (*gorm.DB, error) {
	return p.db.WithContext(ctx), nil
}

// WithContext returns a session bound to the given context.
func (p *PostgresDB) WithContext(ctx context.Context) *gorm.DB {
	return p.db.WithContext(ctx)
}

// PerformTransaction executes the callback inside a database transaction.
func (p *PostgresDB) PerformTransaction(ctx context.Context, callback func(tx *gorm.DB) error) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.PerformTransaction",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "transaction"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return callback(tx)
	})
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Create inserts a new record.
func (p *PostgresDB) Create(ctx context.Context, value interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Create",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "insert"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Create(value).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// CreateMany inserts multiple records in a single statement.
func (p *PostgresDB) CreateMany(ctx context.Context, values interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.CreateMany",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "insert_many"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Create(values).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// FindByID retrieves a record by primary key.
func (p *PostgresDB) FindByID(ctx context.Context, dest interface{}, id interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.FindByID",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "select"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).First(dest, id).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// FindOne retrieves the first record matching the given conditions.
func (p *PostgresDB) FindOne(ctx context.Context, dest interface{}, conds ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.FindOne",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "select"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).First(dest, conds...).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Find retrieves all records matching the given conditions.
func (p *PostgresDB) Find(ctx context.Context, dest interface{}, conds ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Find",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "select"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Find(dest, conds...).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Update saves all fields of the given model (including zero values).
func (p *PostgresDB) Update(ctx context.Context, value interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Update",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "update"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Save(value).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Updates applies partial updates to records matching the given conditions.
// conds are required when the model has a zero primary key; without a WHERE
// clause GORM rejects the update (AllowGlobalUpdate is not enabled).
func (p *PostgresDB) Updates(ctx context.Context, model interface{}, updates interface{}, conds ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Updates",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "update"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	query := p.db.WithContext(ctx).Model(model)
	if len(conds) > 0 {
		query = query.Where(conds[0], conds[1:]...)
	}

	err := query.Updates(updates).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Delete removes records matching the given conditions.
func (p *PostgresDB) Delete(ctx context.Context, value interface{}, conds ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Delete",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "delete"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Delete(value, conds...).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// ListWithPagination retrieves records with offset/limit pagination.
// model is used for table resolution/count (e.g. &User{}); dest receives the page of results (e.g. &[]User{}).
func (p *PostgresDB) ListWithPagination(ctx context.Context, model interface{}, dest interface{}, pageNumber, pageSize int, conds ...interface{}) (total int64, totalPages int64, err error) {
	ctx, span := tracer.Start(ctx, "PostgresDB.ListWithPagination",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "select_with_pagination"),
			attribute.String("db.name", p.name),
			attribute.Int("db.page_number", pageNumber),
			attribute.Int("db.page_size", pageSize),
		))
	defer span.End()

	if pageNumber < 1 {
		return 0, 0, errors.New("page number must be greater than 0")
	}
	if pageSize < 1 {
		return 0, 0, errors.New("page size must be greater than 0")
	}

	query := p.db.WithContext(ctx).Model(model)
	if len(conds) > 0 {
		query = query.Where(conds[0], conds[1:]...)
	}

	if err = query.Count(&total).Error; err != nil {
		span.RecordError(err)
		return 0, 0, err
	}

	totalPages = (total + int64(pageSize) - 1) / int64(pageSize)
	offset := (pageNumber - 1) * pageSize

	if err = query.Offset(offset).Limit(pageSize).Find(dest).Error; err != nil {
		span.RecordError(err)
		return 0, 0, err
	}

	return total, totalPages, nil
}

// AutoMigrate runs GORM auto-migration for the given models.
func (p *PostgresDB) AutoMigrate(ctx context.Context, dst ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.AutoMigrate",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "migrate"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).AutoMigrate(dst...)
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Exec runs a raw SQL statement.
func (p *PostgresDB) Exec(ctx context.Context, sql string, values ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Exec",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "exec"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Exec(sql, values...).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Raw runs a raw SQL query and scans the result into dest.
func (p *PostgresDB) Raw(ctx context.Context, dest interface{}, sql string, values ...interface{}) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Raw",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "raw"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	err := p.db.WithContext(ctx).Raw(sql, values...).Scan(dest).Error
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// Close closes the underlying database connection pool.
func (p *PostgresDB) Close() error {
	sqlDB, err := p.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Ping verifies the database connection is alive.
func (p *PostgresDB) Ping(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "PostgresDB.Ping",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "ping"),
			attribute.String("db.name", p.name),
		))
	defer span.End()

	sqlDB, err := p.db.DB()
	if err != nil {
		span.RecordError(err)
		return err
	}

	pingCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	err = sqlDB.PingContext(pingCtx)
	if err != nil {
		span.RecordError(err)
	}
	return err
}
