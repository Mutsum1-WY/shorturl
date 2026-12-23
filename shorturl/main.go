package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"

	"crypto/sha256"
	"encoding/hex"

	"github.com/go-sql-driver/mysql"
)

func main() {
	// 连接地址（DSN）：账号:密码@tcp(地址:端口)/库名?参数
	dsn := "root:zxtxz3326@tcp(127.0.0.1:3306)/shorturl?charset=utf8mb4&parseTime=True&loc=Local"

	// 1. 创建连接池对象（此时还没发起真实连接）
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("DSN 格式错误: %v", err)
	}
	defer db.Close() // 程序退出前释放连接池

	// 2. 真正发网络包测试连通性
	if err := db.Ping(); err != nil {
		log.Fatalf("连接 MySQL 失败: %v", err)
	}

	fmt.Println("成功连上 MySQL!")

	longURL := "https://www.bilibili.com"
	urlHash := hashURL(longURL)

	tx, err := db.Begin()
	if err != nil {
		log.Fatalf("开启事务失败: %v", err)
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		"INSERT INTO short_urls (original_url, url_hash) VALUES (?, ?)", longURL, urlHash,
	)
	if err != nil {
		var mysqlErr *mysql.MySQLError
		if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062{
			_ = tx.Rollback()
			var existingCode string
			queryErr := db.QueryRow(
				"SELECT short_code FROM short_urls WHERE url_hash = ?",
				urlHash,
			).Scan(&existingCode)
			if queryErr != nil{
				log.Printf("查询旧短码失败: %v", queryErr)
				return
			}
			fmt.Printf("该长链已存在, 直接返回旧短码: %s\n", existingCode)
			return
		}
		log.Printf("插入失败: %v", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		log.Printf("获取自增id失败: %v", err)
		return
	}

	shortCode := encodeBase62(id)
	updateRes, err := tx.Exec(
		"UPDATE short_urls SET short_code = ? WHERE id = ?", shortCode, id,
	)
	if err != nil {
		log.Printf("更新短码失败: %v", err)
		return
	}

	affected, err := updateRes.RowsAffected()
	if err != nil {
		log.Printf("获取影响行数失败: %v", err)
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("提交事务失败: %v", err)
		return
	}

	fmt.Printf("事务提交成功! id = %d -> short_code = %s, 影响行数: %d\n", id, shortCode, affected)
	fmt.Printf("SHA-256 哈希 (%d 位): %s\n", len(urlHash), urlHash)

	/*res, err := db.Exec(
		"INSERT INTO short_urls (original_url, url_hash) VALUES (?, ?)", longURL, urlHash,
	)

	if err != nil {
		log.Fatalf("插入失败： %v", err)
	}

	id, err := res.LastInsertId()
	if err != nil{
		log.Fatalf("获取自增id失败: %v", err)
	}
	fmt.Printf("写入成功！分配到 id = %d\n", id)
	shortCode := encodeBase62(id)
	updateRes, err := db.Exec(
		"UPDATE short_urls SET short_code = ? WHERE id = ?", shortCode, id,
	)
	if(err != nil){
		log.Fatalf("短码更新失败: %v", err)
	}

	affected, err := updateRes.RowsAffected()
	if err != nil {
		log.Fatalf("获取影响行数失败: %v", err)
	}
	fmt.Printf("短码写回成功！id = %d -> short_code = %s, 影响行数: %d\n", id, shortCode, affected)*/
}

const base62Chars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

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
