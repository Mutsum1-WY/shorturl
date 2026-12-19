package main

import (
	"database/sql"
	"fmt"
	"log"

	_ "github.com/go-sql-driver/mysql"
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

	fmt.Println("成功连上 MySQL！")
	
	longURL := "https://www.bilibili.com"
	urlHash := "go_test_hash_1"

	res, err := db.Exec(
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
}