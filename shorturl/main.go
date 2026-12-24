package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"

	"github.com/go-sql-driver/mysql"
)

const base62Chars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func main() {
	// 连接地址（DSN）：账号:密码@tcp(地址:端口)/库名?参数
	// 注意：后续推 GitHub 前别把明文密码一起提交，第 12 步再抽到环境变量
	dsn := "root:zxtxz3326@tcp(127.0.0.1:3306)/shorturl?charset=utf8mb4&parseTime=True&loc=Local"

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("DSN 格式错误: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("连接 MySQL 失败: %v", err)
	}
	fmt.Println("成功连上 MySQL!")

	longURL := "https://www.bilibili.com"

	// 测试 1：写入长链（若库里还没这条，走正常插入；已有则直接走 1062 查回旧短码）
	shortCode1, err := createShortURL(db, longURL)
	if err != nil {
		log.Fatalf("测试 1 - 生成短码失败: %v", err)
	}
	fmt.Printf("测试 1 - 返回短码: %s\n", shortCode1)

	// 测试 2：再次写入同一长链（预期触发 1062，拿回同一个短码）
	shortCode2, err := createShortURL(db, longURL)
	if err != nil {
		log.Fatalf("测试 2 - 重复写入失败: %v", err)
	}
	fmt.Printf("测试 2 - 重复写入返回短码: %s（两次是否一致: %v）\n", shortCode2, shortCode1 == shortCode2)

	// 测试 3：拿真实短码独立反查原长链
	originalURL, err := getOriginalURL(db, shortCode1)
	if err != nil {
		log.Fatalf("测试 3 - 反查失败: %v", err)
	}
	fmt.Printf("测试 3 - 反查成功: %s -> %s\n", shortCode1, originalURL)

	// 测试 4：坏输入测试——查不存在的短码，区分“查无此码”和“数据库报错”
	badCode := "zzz999"
	_, err = getOriginalURL(db, badCode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			fmt.Printf("测试 4 - 短码 %s 不存在（正常业务分支，程序未崩）\n", badCode)
		} else {
			log.Fatalf("测试 4 - 数据库报错: %v", err)
		}
	} else {
		fmt.Printf("测试 4 - 意外查到了短码 %s\n", badCode)
	}
}

// createShortURL 负责写入长链并生成短码；若长链已存在（Error 1062），直接返回已有短码
func createShortURL(db *sql.DB, longURL string) (string, error) {
	urlHash := hashURL(longURL)

	tx, err := db.Begin()
	if err != nil {
		return "", fmt.Errorf("开启事务失败: %w", err)
	}
	// 如果前面已经 Commit 或 Rollback，函数退出时的这次 Rollback 会直接空转返回 sql.ErrTxDone
	defer tx.Rollback()

	res, err := tx.Exec(
		"INSERT INTO short_urls (original_url, url_hash) VALUES (?, ?)", longURL, urlHash,
	)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
			// 先归还事务独占的连接，再走 db.QueryRow 查旧短码，避免单请求死占两条连接
			_ = tx.Rollback()

			var existingCode string
			queryErr := db.QueryRow(
				"SELECT short_code FROM short_urls WHERE url_hash = ?", urlHash,
			).Scan(&existingCode)
			if queryErr != nil {
				return "", fmt.Errorf("冲突后查询已有短码失败: %w", queryErr)
			}
			return existingCode, nil
		}
		return "", fmt.Errorf("插入长链失败: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return "", fmt.Errorf("获取自增 id 失败: %w", err)
	}

	shortCode := encodeBase62(id)
	updateRes, err := updateShortCode(tx, shortCode, id)
	if err != nil {
		return "", fmt.Errorf("更新短码失败: %w", err)
	}

	affected, err := updateRes.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("获取影响行数失败: %w", err)
	}
	if affected != 1 {
		return "", fmt.Errorf("更新短码影响行数异常: %d", affected)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("提交事务失败: %w", err)
	}

	return shortCode, nil
}

// getOriginalURL 根据短码反查原长链
func getOriginalURL(db *sql.DB, shortCode string) (string, error) {
	var originalURL string
	err := db.QueryRow(
		"SELECT original_url FROM short_urls WHERE short_code = ?", shortCode,
	).Scan(&originalURL)
	if err != nil {
		// 必须用 %w 保留原始错误，外面才能用 errors.Is 认出 sql.ErrNoRows
		return "", fmt.Errorf("查询短码 %s 失败: %w", shortCode, err)
	}
	return originalURL, nil
}

func updateShortCode(tx *sql.Tx, shortCode string, id int64) (sql.Result, error) {
	return tx.Exec(
		"UPDATE short_urls SET short_code = ? WHERE id = ?", shortCode, id,
	)
}

func encodeBase62(id int64) string {
	if id == 0 {
		return "0"
	}

	var buf []byte
	for id > 0 {
		rem := id % 62
		buf = append(buf, base62Chars[rem])
		id /= 62
	}

	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

func hashURL(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])
}