package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"me/internal/structs"
)

// Local file tracker.
type Store[T structs.Record] struct {
	Dir   string
	index *Index
}

// Store 给存量文件进行重建索引
func (this *Store[T]) ReIndex() error {

	// 删除旧索引
	if err := DeleteIndex(this.Dir); err != nil {
		return fmt.Errorf("failed to delete old index: %w", err)
	}
	this.index = nil

	// 创建新的空索引
	newIndex, err := CreateIndex(this.Dir)
	if err != nil {
		return fmt.Errorf("failed to create new index: %w", err)
	}
	this.index = newIndex // 尽量不要让this.index 为 nil 太久...

	// 遍历文件，逐个加入索引
	entries, err := os.ReadDir(this.Dir)
	if err != nil {
		return fmt.Errorf("failed to read files to rebuild index: %w", err)
	}

	var t T

	for _, entry := range entries {
		// 跳过路径
		if entry.IsDir() {
			continue
		}

		name := entry.Name()

		// 跳过索引和临时文件
		if strings.HasPrefix(name, ".") || name == INDEX_FILENAME || filepath.Ext(name) == ".tmp" {
			continue
		}

		// 拿到文件
		ext := filepath.Ext(name)[1:] // remove dot, e.g., ".json" -> "json"
		if ext != t.GetExt() {
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))

		// 获取文件时间戳，作为索引时间戳
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("failed to get info for file %s: %w", name, err)
		}

		// 加入索引
		newIndex.Add(id, info.ModTime().Unix(), "")
	}
	// 替换索引
	this.index = newIndex
	this.index.Commit()

	return nil
}

// 创建一个Store存储对象，并读取它的索引。
func NewStore[T structs.Record](dir string) (*Store[T], error) {

	// 先尝试创建文件夹。
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("Create store dir: %w", err)
	}

	// 尝试重索引，正常情况下应该是空文件夹，索引应该为空。
	store := &Store[T]{
		Dir:   dir,
		index: nil,
	}

	if err := store.ReIndex(); err != nil {
		return nil, fmt.Errorf("failed to initialize index: %w", err)
	}

	// 尝试打开初始化的索引。
	index, err := OpenIndex(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to open the initialized index: %w", err)
	}

	store.index = index
	return store, nil
}

// Store 保存记录
func (this *Store[T]) Save(record T) error {
	id := record.ID()
	ext := record.GetExt()
	var fileName string = id + "." + ext

	// 读取文件二进制
	b, err := record.GetBytes()
	if err != nil {
		return fmt.Errorf("failed to get bytes from record before attempting saving file %s: %w", fileName, err)
	}

	// 将二进制写入磁盘
	path := filepath.Join(this.Dir, fileName)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("failed to save file %s: %w", fileName, err)
	}

	// 更新索引
	return this.index.Add(id, time.Now().Unix(), "").Commit()
}
