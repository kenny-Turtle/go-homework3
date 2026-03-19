package project

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// 题目1：模型定义
// 假设你要开发一个博客系统，有以下几个实体： User （用户）、 Post （文章）、 Comment （评论）。
// 要求 ：
// 使用Gorm定义 User 、 Post 和 Comment 模型，其中 User 与 Post 是一对多关系（一个用户可以发布多篇文章）， Post 与 Comment 也是一对多关系（一篇文章可以有多个评论）。
// 编写Go代码，使用Gorm创建这些模型对应的数据库表。

// 题目2：关联查询
// 基于上述博客系统的模型定义。
// 要求 ：
// 编写Go代码，使用Gorm查询某个用户发布的所有文章及其对应的评论信息。
// 编写Go代码，使用Gorm查询评论数量最多的文章信息。

// 题目3：钩子函数
// 继续使用博客系统的模型。
// 要求 ：
// 为 Post 模型添加一个钩子函数，在文章创建时自动更新用户的文章数量统计字段。
// 为 Comment 模型添加一个钩子函数，在评论删除时检查文章的评论数量，如果评论数量为 0，则更新文章的评论状态为 "无评论"。

type User struct {
	ID        uint           `gorm:"primaryKey"`
	Email     string         `gorm:"size:128;uniqueIndex;not null"`
	Name      string         `gorm:"size:64;not null"`
	PostCount int            `gorm:"default:0"`
	Posts     []Post         `gorm:"foreignKey:UserID"` // 一对多：用户-文章
	DeletedAt gorm.DeletedAt `gorm:"index"`             // 软删除
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Post struct {
	ID            uint           `gorm:"primaryKey"`
	UserID        uint           `gorm:"index;not null"` // 多对一：文章-用户
	Title         string         `gorm:"size:128;not null"`
	Content       string         `gorm:"size:512;not null"`
	Comments      []Comment      `gorm:"foreignKey:PostID"` // 一对多：文章-评论
	CommentStatus string         `gorm:"default:有评论"`
	DeletedAt     gorm.DeletedAt `gorm:"index"` // 软删除
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Comment struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"index;not null"` // 外键：评论者
	PostID    uint   `gorm:"index;not null"` // 外键：关联文章
	Content   string `gorm:"size:512;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// 为 Post 模型添加一个钩子函数，在文章创建时自动更新用户的文章数量统计字段。
func (p *Post) BeforeCreate(tx *gorm.DB) error {
	ctx := tx.Statement.Context
	// 更新用户的文章数量统计字段
	// 问题1: 为什么使用Table("users")而不是Model(&User{})？
	// 问题1: 使用Table("users")而不是Model(&User{})更新用户的文章数量统计字段
	// 解决: 问题1: 使用Table("users")更新用户的文章数量统计字段

	if err := tx.WithContext(ctx).Table("users").
		Where("id=?", p.UserID).
		Update("post_count", gorm.Expr("post_count+?", 1)).Error; err != nil {
		return fmt.Errorf("更新用户文章数失败: %w", err)
	}
	return nil
}

// 为 Comment 模型添加一个钩子函数，在评论删除时检查文章的评论数量，如果评论数量为 0，则更新文章的评论状态为 "无评论"。
func (c *Comment) BeforeDelete(tx *gorm.DB) error {
	ctx := tx.Statement.Context
	// 检查文章的评论数量
	postId := c.PostID
	// select count(*) from comments where post_id=?
	var count int64
	if err := tx.WithContext(ctx).Model(&Comment{}).
		Where("post_id=?", postId).
		Count(&count).Error; err != nil {
		return fmt.Errorf("统计评论数失败: %w", err)
	}
	if count-1 == 0 {
		// 更新文章的评论状态为 "无评论"
		// 下方这样的写法导致的sql是
		// UPDATE `posts` SET `comment_status`="无评论",`updated_at`="2026-03-19 08:04:29.135" WHERE id=6 AND `id` = 12
		// 为什么会出现一个 id=12的条件？
		//   GORM 在钩子的事务上下文（tx）中，会自动继承当前操作的主键条件，
		//   在前一步删除评论时，它的id是12, 所以下面这里会拼接一个id=12的条件
		// if err := tx.WithContext(ctx).Table("posts").
		// 	Where("id=?", postId).
		// 	Update("comment_status", "无评论").Error; err != nil {
		// 	return fmt.Errorf("更新文章评论状态失败: %w", err)
		// }
		// 然后单纯使用 Model(&Post{})的话，它实际操作的表又是comment表，而不是posts表
		// =======Session(&gorm.Session{NewDB: true})重置操作模型，清空上下文的Comment主键条件
		if err := tx.WithContext(ctx).
			Session(&gorm.Session{NewDB: true}). // 清空上下文默认条件（关键！）
			Table("posts").                      // 强制指定posts表
			Where("id = ?", postId).             // 仅指定post的ID
			Update("comment_status", "无评论").Error; err != nil {
			return fmt.Errorf("更新文章评论状态失败: %w", err)
		}
	}
	return nil
}

// 查询某个用户发布的所有文章及其对应的评论信息
func queryPostsAndComments(ctx context.Context, db *gorm.DB, userID uint) ([]Post, error) {
	var posts []Post
	if err := db.WithContext(ctx).
		Preload("Comments"). // 预加载评论
		Where("user_id=?", userID).
		Find(&posts).Error; err != nil {
		return nil, fmt.Errorf("查询用户文章失败: %w", err)
	}
	return posts, nil
}

// 使用Gorm查询评论数量最多的文章信息。
func queryMostCommentedPost(ctx context.Context, db *gorm.DB) ([]Post, error) {
	// 先查询评论数量最多的文章ID(可能是多个)
	var maxCount int64
	if err := db.WithContext(ctx).
		Model(&Comment{}).
		Select("COUNT(*)").
		Group("post_id").
		Order("COUNT(*) DESC").
		Limit(1).
		Scan(&maxCount).Error; err != nil {
		return nil, fmt.Errorf("查询最多评论文章失败: %w", err)
	}
	if maxCount == 0 {
		return nil, errors.New("暂无评论数据") // 没有文章被评论
	}
	// 查询评论数等于最大数的文章ID
	var postIDs []uint
	if err := db.WithContext(ctx).
		Model(&Comment{}).
		Select("post_id").
		Group("post_id").
		Having("COUNT(*) = ?", maxCount).
		Pluck("post_id", &postIDs).Error; err != nil {
		return nil, fmt.Errorf("查询最多评论文章ID失败: %w", err)
	}
	// 查询文章详情
	var posts []Post
	if err := db.WithContext(ctx).
		Where("id IN ?", postIDs).
		Find(&posts).Error; err != nil {
		return nil, fmt.Errorf("查询最多评论文章失败: %w", err)
	}
	return posts, nil
}
