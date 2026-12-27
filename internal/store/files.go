package store

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"me/internal/structs"
)

// Local file tracker.
type Store[T structs.Record] struct {
	Dir     string
	FileExt string
	index   *Index
	factory func(id string) (T, error)
}

// 创建一个Store存储对象，并读取它的索引。
func NewStore[T structs.Record](dir string, fileExt string, factory func(id string) (T, error)) (*Store[T], error) {

	// 先尝试创建文件夹。
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("Create store dir: %w", err)
	}

	// 尝试重索引，正常情况下应该是空文件夹，索引应该为空。
	store := &Store[T]{
		Dir:     dir,
		FileExt: fileExt,
		index:   nil,
		factory: factory,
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

// 对每个合法的文件作相同的处理
func (this *Store[T]) processValidFiles(proc func(id string) error) error {
	// 遍历文件
	entries, err := os.ReadDir(this.Dir)
	if err != nil {
		return fmt.Errorf("failed to read files to rebuild index: %w", err)
	}

	var errorList []error

	for _, entry := range entries {
		// 跳过路径
		if entry.IsDir() {
			continue
		}

		// 跳过索引和临时文件
		fileNameWithExt := entry.Name()
		if strings.HasPrefix(fileNameWithExt, ".") || fileNameWithExt == INDEX_FILENAME || filepath.Ext(fileNameWithExt) == ".tmp" {
			continue
		}

		// 过滤无效文件拓展
		fileExt := strings.TrimPrefix(filepath.Ext(fileNameWithExt), ".")
		if fileExt != this.FileExt {
			continue
		}

		// 拿到文件名(即ID)并处理
		id := strings.TrimSuffix(fileNameWithExt, filepath.Ext(fileNameWithExt)) // 文件名即ID
		if err := proc(id); err != nil {
			errorList = append(errorList, fmt.Errorf("process %s: %w", id, err))
		}
	}

	if len(errorList) > 0 {
		return errors.Join(errorList...)
	}

	return nil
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

	processErr := this.processValidFiles(func(id string) error {
		record, err := this.factory(id)

		if err != nil {
			return fmt.Errorf("failed to create record: %w", err)
		}

		// 加入索引
		newIndex.Add(id, record.Time(), "")
		return nil
	})

	if processErr != nil {
		return fmt.Errorf("failed to process valid files: %w", processErr)
	}

	// 替换索引
	this.index = newIndex
	return this.index.Commit()
}

// Store 保存记录
func (this *Store[T]) Save(record T) error {
	id := record.ID()
	ext := this.FileExt
	var fileName string = id + "." + ext

	// 读取文件二进制
	b, err := record.Marshal()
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

func (this *Store[T]) List(offset int, limit int) ([]T, error) {

	index := this.index

	idList, err := index.List(offset, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to read list from index: %w", err)
	}

	var records []T
	for _, id := range idList {
		record, err := this.factory(id)
		if err != nil {
			log.Printf("failed to read record %s: %v", id, err)
			continue
		}
		records = append(records, record)
	}

	return records, nil
}
