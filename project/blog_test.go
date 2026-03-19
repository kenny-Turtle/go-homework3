package project

import (
	"context"
	"fmt"
	"homework3/testutil"
	"testing"

	"gorm.io/gorm"
)

// 创建数据
func migrate(db *gorm.DB) error {
	return db.AutoMigrate(&User{}, &Post{}, &Comment{})
}

// 初始化数据
func seedData(db *gorm.DB) error {
	// 创建用户数据
	var count int64
	if err := db.Model(&User{}).Count(&count).Error; err != nil {
		return fmt.Errorf("删除失败: %w", err)
	}
	if count > 0 {
		return nil // 已有数据，跳过初始化
	}

	// 步骤1：创建用户（无关联数据）
	users := []User{
		{Name: "Alice", Email: "alice@example.com"},
		{Name: "Bob", Email: "bob@example.com"},
		{Name: "Charlie", Email: "charlie@example.com"},
		{Name: "David", Email: "david@example.com"},
		{Name: "Eve", Email: "eve@example.com"},
	}
	if err := db.Create(&users).Error; err != nil {
		return fmt.Errorf("创建用户失败: %w", err)
	}

	// 步骤2：创建文章（关联用户）
	posts := []Post{
		{UserID: users[0].ID, Title: "Alice-Post-Title-1", Content: "Alice-Post-Content1"},
		{UserID: users[0].ID, Title: "Alice-Post-Title-2", Content: "Alice-Post-Content2"},
		{UserID: users[1].ID, Title: "Bob-Post-Title-1", Content: "Bob-Post-Content1"},
		{UserID: users[2].ID, Title: "Charlie-Post-Title-1", Content: "Charlie-Post-Content1"},
		{UserID: users[3].ID, Title: "David-Post-Title-1", Content: "David-Post-Content1"},
	}
	if err := db.Create(&posts).Error; err != nil {
		return fmt.Errorf("创建文章失败: %w", err)
	}

	// 步骤3：创建评论（关联文章+用户）
	comments := []Comment{
		// Alice的第一篇文章（2条评论）
		{PostID: posts[0].ID, UserID: users[0].ID, Content: "Alice-Post1-Comment-Content-1"},
		{PostID: posts[0].ID, UserID: users[1].ID, Content: "Alice-Post1-Comment-Content-2"},
		// Alice的第二篇文章（2条评论）
		{PostID: posts[1].ID, UserID: users[0].ID, Content: "Alice-Post2-Comment-Content-1"},
		{PostID: posts[1].ID, UserID: users[1].ID, Content: "Alice-Post2-Comment-Content-2"},
		// Bob的文章（2条评论）
		{PostID: posts[2].ID, UserID: users[0].ID, Content: "Bob-Post1-Comment-Content-1"},
		{PostID: posts[2].ID, UserID: users[1].ID, Content: "Bob-Post1-Comment-Content-2"},
		// Charlie的文章（2条评论）
		{PostID: posts[3].ID, UserID: users[0].ID, Content: "Charlie-Post1-Comment-Content-1"},
		{PostID: posts[3].ID, UserID: users[1].ID, Content: "Charlie-Post1-Comment-Content-2"},
		// David的文章（3条评论，故意设置为最多）
		{PostID: posts[4].ID, UserID: users[0].ID, Content: "David-Post1-Comment-Content-1"},
		{PostID: posts[4].ID, UserID: users[1].ID, Content: "David-Post1-Comment-Content-2"},
		{PostID: posts[4].ID, UserID: users[2].ID, Content: "David-Post1-Comment-Content-3"},
	}
	if err := db.Create(&comments).Error; err != nil {
		return fmt.Errorf("创建评论失败: %w", err)
	}

	return nil

}

// ==== 测试流程 ====
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := testutil.NewTestDB(t, "blog.db")

	// 先删除旧表
	db.Migrator().DropTable(&Comment{}, &Post{}, &User{})

	// 迁移数据库结构
	if err := migrate(db); err != nil {
		t.Fatalf("数据库迁移失败: %v", err)
	}
	// 初始化测试数据
	if err := seedData(db); err != nil {
		t.Fatalf("初始化测试数据失败: %v", err)
	}
	return db
}

// 更新用户文章数
func TestPostBeforeCreateHook(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	// 新增一片文章（Eve,ID=5)
	newPost := Post{
		UserID:  5,
		Title:   "Eve-Post-Title-1",
		Content: "Eve-Post-Context-1",
	}
	if err := db.WithContext(ctx).Create(&newPost).Error; err != nil {
		t.Fatalf("新增文章失败: %v", err)
	}

	// 验证文章数是否+1
	var user User
	db.First(&user, 5) //select * from user where id = 5
	if user.PostCount != 1 {
		t.Errorf("Eve的文章数应为1，实际为%v", user.PostCount)
	}
	t.Logf("PostBeforeCreate钩子测试通过")
}

// 删除评论
func TestCommentBeforeDeleteHook(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	evePost := Post{
		UserID:  5, // Eve的用户ID
		Title:   "Eve-Post-Title-1",
		Content: "Eve-Post-Content-1",
	}
	if err := db.WithContext(ctx).Create(&evePost).Error; err != nil {
		t.Fatalf("创建Eve的文章失败: %v", err)
	}
	fmt.Println(">>>>>>>>>>>>>>>>>>>>evePost:", evePost)
	postID := evePost.ID
	comment := Comment{
		PostID:  postID,
		UserID:  5,
		Content: "Eve-Comment-Content-1",
	}
	if err := db.WithContext(ctx).Create(&comment).Error; err != nil {
		t.Fatalf("新增评论失败: %v", err)
	}
	fmt.Println(">>>>>>>>>>>>>>>>>>>>comment:", comment)

	// 删除该评论
	if err := db.WithContext(ctx).Delete(&comment).Error; err != nil {
		t.Fatalf("删除评论失败: %v", err)
	}
	fmt.Println(">>>>>>>>>>>>>>>>>>>>comment:", comment)

	//重新查询Post（避免缓存），并增加错误处理
	var postAfter Post
	if err := db.First(&postAfter, postID).Error; err != nil {
		t.Fatalf("查询文章删除评论后状态失败: %v", err)
	}
	fmt.Println(">>>>>>>>>>>>>>>>>>>>postAfter:", postAfter)

	// 验证最终状态
	if postAfter.CommentStatus != "无评论" {
		t.Errorf("评论删除后状态错误，预期「无评论」，实际「%s」", postAfter.CommentStatus)
	}

	t.Logf("CommentBeforeDeleted钩子测试通过")
}
func TestQueryPostsAndComments(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	// 查询Alice（ID=1）的所有文章及评论
	posts, err := queryPostsAndComments(ctx, db, 1)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}

	// 验证结果
	if len(posts) != 2 {
		t.Errorf("Alice的文章数错误，预期2，实际%d", len(posts))
	}
	if len(posts[0].Comments) != 2 {
		t.Errorf("Alice第一篇文章评论数错误，预期2，实际%d", len(posts[0].Comments))
	}
	t.Log("用户文章+评论查询测试通过")
}
func TestQueryMostCommentedPost(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	// 查询最多评论的文章
	posts, err := queryMostCommentedPost(ctx, db)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}

	// 验证结果（David的文章ID=5，3条评论，是最多的）
	if len(posts) != 1 || posts[0].ID != 5 {
		t.Errorf("最多评论文章查询错误，预期ID=5，实际%v", posts)
	}
	t.Log("最多评论文章查询测试通过")
}
func TestAll(t *testing.T) {
	t.Run("PostHook", TestPostBeforeCreateHook)
	t.Run("CommentHook", TestCommentBeforeDeleteHook)
	t.Run("QueryPosts", TestQueryPostsAndComments)
	t.Run("QueryMostCommented", TestQueryMostCommentedPost)
}
