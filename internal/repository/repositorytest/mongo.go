package repositorytest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/codfrm/cago/configs"
	"github.com/codfrm/cago/configs/memory"
	"github.com/codfrm/cago/database/mongo"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	driver "go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// MongoEnv 是连接真实 MongoDB 的一次性测试库
type MongoEnv struct {
	Ctx          context.Context
	DB           *driver.Database
	DatabaseName string
}

// SetupMongo 读取 DSP2B_TEST_MONGO_URI 初始化 cago mongo，每次测试使用随机临时库并在结束时删除
func SetupMongo(t testing.TB) *MongoEnv {
	t.Helper()
	uri := os.Getenv("DSP2B_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("DSP2B_TEST_MONGO_URI 未配置，跳过 MongoDB 集成测试")
	}
	dbName := "dsp2b_test_" + primitive.NewObjectID().Hex()
	ctx := context.Background()
	cfg, err := configs.NewConfig("repository-test", configs.WithSource(memory.NewSource(map[string]interface{}{
		"mongo": map[string]interface{}{
			"uri":      uri,
			"database": dbName,
		},
	})))
	require.NoError(t, err)
	require.NoError(t, mongo.Mongo(ctx, cfg))
	client := mongo.Default().Client()
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	require.NoError(t, client.Ping(pingCtx, readpref.Primary()), "连接测试 MongoDB 失败")

	db := client.Database(dbName)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := db.Drop(cleanupCtx); err != nil {
			t.Errorf("删除测试数据库 %s 失败: %v", dbName, err)
		}
		names, err := client.ListDatabaseNames(cleanupCtx, bson.M{"name": dbName})
		if err != nil {
			t.Errorf("检查测试数据库 %s 是否删除失败: %v", dbName, err)
		} else if len(names) != 0 {
			t.Errorf("测试数据库 %s 删除后仍存在: %v", dbName, names)
		}
		if err := client.Disconnect(cleanupCtx); err != nil {
			t.Errorf("关闭测试 MongoDB 连接失败: %v", err)
		}
	})
	return &MongoEnv{
		Ctx:          ctx,
		DB:           db,
		DatabaseName: dbName,
	}
}
