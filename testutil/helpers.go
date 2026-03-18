package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joho/godotenv"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// 全局变量 （保证.env只加载一次
var (
	envLoaded bool      // 标记是否已加载.env文件
	envOnce   sync.Once // 保证loadEnv()只执行一次（即使是多协程调用）
)

// DBType represents the type of database 定义数据库类型的枚举（避免手写字符串出错）
type DBType string

const (
	DBTypeSQLite   DBType = "sqlite"   // SQLite数据库类型
	DBTypeMySQL    DBType = "mysql"    // MySQL数据库类型
	DBTypePostgres DBType = "postgres" // PostgreSQL数据库类型
)

func loadEnv() {
	envOnce.Do(func() { // 保证只加载一次
		// 获取当前文件（helpers.go)的路径
		_, currentFile, _, ok := runtime.Caller(0)
		if !ok {
			return
		}

		// 从当前文件路径，找到example目录（上一级）
		testutilDir := filepath.Dir(currentFile)
		examplesDir := filepath.Dir(testutilDir)

		// 从example目录加载.env文件
		envPath := filepath.Join(examplesDir, ".env")
		if err := godotenv.Load(envPath); err != nil {
			return
		}
		envLoaded = true
	})
}

func getDBType() DBType {
	loadEnv()
	dbType := os.Getenv("TEST_DB_TYPE") // 读取环境变量TEST_DB_TYPE
	switch dbType {
	case "mysql":
		return DBTypeMySQL
	case "postgres", "postgresql":
		return DBTypePostgres
	default:
		return DBTypeSQLite // 默认用sqllite数据库
	}
}
func getDBDir() (string, error) {
	// Get the directory where this file (helpers.go) is located
	// This file is in examples/testutil directory
	// 定位example目录（上一级）
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		return "", os.ErrInvalid
	}

	// Get the examples directory (parent of testutil)
	testutilDir := filepath.Dir(currentFile)
	examplesDir := filepath.Dir(testutilDir)

	// The db directory is examples/db
	dbDir := filepath.Join(examplesDir, "db")

	// Ensure db directory exists
	// 确保db目录存在（如果不存在，创建它）
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return "", err
	}

	return dbDir, nil
}
func NewTestDB(t *testing.T, filename string) *gorm.DB {
	t.Helper() // 标记为测试辅助函数（报错时定位到测试用例，而非这里）

	// 获取数据库类型
	dbType := getDBType()
	var db *gorm.DB
	var err error

	// 根据类型，创建对应的数据库连接
	switch dbType {
	case DBTypeSQLite:
		db, err = newSQLiteDB(t, filename)
	case DBTypeMySQL:
		db, err = newMySQLDB(t)
	case DBTypePostgres:
		db, err = newPostgresDB(t)
	default:
		t.Fatalf("unsupported database type: %s", dbType) // 测试终止
	}

	if err != nil {
		t.Fatalf("open database: %v", err) // 测试终止
	}

	// Get the underlying *sql.DB to configure connection pool settings
	// Connection pool settings are configured on the underlying database connection,
	// not in gorm.Config, because they are database-specific settings
	// 配置数据库连接池（性能优化）
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get generic db: %v", err)
	}

	// Connection pool configuration:
	// - SetMaxIdleConns: Maximum number of idle connections in the pool
	//   (connections that are open but not currently in use)
	// - SetMaxOpenConns: Maximum number of open connections to the database
	//   (total connections, including idle and in-use)
	// - SetConnMaxLifetime: Maximum amount of time a connection may be reused
	//   (prevents using stale connections)
	// 连接池参数
	sqlDB.SetMaxIdleConns(2)                   // Keep 2 idle connections ready 最大空闲连接数
	sqlDB.SetMaxOpenConns(5)                   // Allow up to 5 concurrent connections 最大打开连接数
	sqlDB.SetConnMaxLifetime(30 * time.Minute) // Reuse connections for up to 30 minutes 选择最大复用时间

	// 测试结束后自动关闭连接（避免资源浪费）
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	return db
}
func newSQLiteDB(t *testing.T, filename string) (*gorm.DB, error) {
	// Get the db directory where SQLite files should be stored
	// 定位db目录（example/db）
	dbDir, err := getDBDir()
	if err != nil {
		return nil, err
	}

	// Ensure filename contains "sqlite"
	if filename == "" {
		filename = "test.sqlite.db"
	} else {
		// Extract base name and extension
		// 自动给文件名加 _sqlite后缀（比如传入“abc”，则会生成“abc_sqlite.db”）
		ext := filepath.Ext(filename)
		if ext == "" {
			ext = ".db"
		}
		base := filename[:len(filename)-len(ext)]
		if base == "" {
			base = "test"
		}
		// Check if "sqlite" is already in the filename (case-insensitive check)
		baseLower := strings.ToLower(base)
		if !strings.Contains(baseLower, "sqlite") {
			filename = base + "_sqlite" + ext
		} else {
			filename = base + ext
		}
	}

	// Database file will be stored in db directory (examples/db)
	// 拼接SQLite文件路径（example/db/xxx.sqlite.db）
	dbPath := filepath.Join(dbDir, filename)

	// Configure GORM with:
	// 1. Logger: Control SQL logging level
	//    - Silent: No logs
	//    - Error: Only errors
	//    - Warn: Errors and warnings
	//    - Info: All SQL queries (default)
	// 2. NamingStrategy: Customize table and column naming
	//    - TableName: How struct names map to table names
	//    - ColumnName: How field names map to column names
	//    - JoinTableName: How join table names are generated
	//    - SchemaName: Schema name for databases that support it
	// 创建GORM连接，配置日志和表名规则
	return gorm.Open(sqlite.Open(dbPath), &gorm.Config{
		// Logger configuration
		Logger: logger.Default.LogMode(logger.Info), // Silent for tests, use logger.Info for development

		// NamingStrategy: Customize how GORM names tables and columns
		// 表名规则
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   "",    // Prefix for all table names (e.g., "app_") 表名前缀
			SingularTable: false, // Use singular table names (User -> user instead of users) 表名是否单数
			NoLowerCase:   false, // Disable automatic lowercasing 是否禁用小写
			NameReplacer:  nil,   // Custom name replacer function 自定义名称替换函数
		},
	})
}

// newMySQLDB creates a MySQL database connection
// Connection string is read from TEST_MYSQL_DSN environment variable or .env file
// Format: user:password@tcp(localhost:3306)/testdb?charset=utf8mb4&parseTime=True&loc=Local
func newMySQLDB(t *testing.T) (*gorm.DB, error) {
	loadEnv()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		dsn = "root:password@tcp(localhost:3306)/testdb?charset=utf8mb4&parseTime=True&loc=Local"
		t.Logf("using default MySQL DSN, set TEST_MYSQL_DSN in .env file or environment variable to override")
	}

	return gorm.Open(mysql.Open(dsn), &gorm.Config{
		// Logger: Set to logger.Info to see all SQL queries in development
		Logger: logger.Default.LogMode(logger.Silent),

		// NamingStrategy: Customize table and column naming
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   "",
			SingularTable: false,
			NoLowerCase:   false,
		},
	})
}

// newPostgresDB creates a PostgreSQL database connection
// Connection string is read from TEST_POSTGRES_DSN environment variable or .env file
// Format: host=localhost user=postgres password=password dbname=testdb port=5432 sslmode=disable TimeZone=Asia/Shanghai
func newPostgresDB(t *testing.T) (*gorm.DB, error) {
	loadEnv()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		dsn = "host=localhost user=postgres password=password dbname=testdb port=5432 sslmode=disable TimeZone=Asia/Shanghai"
		t.Logf("using default PostgreSQL DSN, set TEST_POSTGRES_DSN in .env file or environment variable to override")
	}

	// 创建连接
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Logger: Set to logger.Info to see all SQL queries in development
		Logger: logger.Default.LogMode(logger.Silent),

		// NamingStrategy: Customize table and column naming
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   "",
			SingularTable: false,
			NoLowerCase:   false,
		},
	})
}
