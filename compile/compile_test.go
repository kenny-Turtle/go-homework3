package compile

import (
	"homework3/testutil"
	"testing"
)

func TestCompile(t *testing.T) {
	// 调用testutil.NewTestDB
	db := testutil.NewTestDB(t, "test_compile.db")
	if db == nil {
		t.Fatal("testutil.NewTestDB返回nil")
	}
	t.Log("✅ 编译正常！testutil调用成功！")
}
