package store

import (
	"fmt"
	"me/internal/store/pb"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"google.golang.org/protobuf/proto"
)

const INDEX_FILENAME = "index.db"

// Index 管理记录的索引，使用 protobuf 格式持久化。
type Index struct {
	path    string
	mu      sync.Mutex
	entries []*pb.IndexEntry
	nextSeq int64
}

// Index 根据对象的path从磁盘加载索引
func (this *Index) load() error {
	data, err := os.ReadFile(this.path)
	if err != nil {
		return err
	}

	var file pb.IndexFile
	if err := proto.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("unmarshal index file: %w", err)
	}

	this.entries = file.Entries

	// 找到最大seq
	this.nextSeq = 1
	for _, e := range this.entries {
		if e.Seq < this.nextSeq {
			continue
		}

		this.nextSeq = e.Seq + 1
	}

	return nil
}

// Index 根据对象的path原子写入索引到磁盘
func (this *Index) save() error {
	file := &pb.IndexFile{
		Version: 1,
		Entries: this.entries,
	}

	data, err := proto.Marshal(file)
	if err != nil {
		return fmt.Errorf("marshal index: %w", err)
	}

	tmp := this.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp: %w", err)
	}

	return os.Rename(tmp, this.path)
}

// Index 删除索引文件
func (this *Index) delete() error {
	err := os.Remove(this.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Index 通过错误信息判定是否存在并可读
func (this *Index) getReadErr() error {
	_, err := os.Stat(this.path)
	return err
}

// Index 添加一条记录到索引
func (this *Index) Add(id string, timestamp int64, extFields string) *Index {
	this.mu.Lock()
	defer this.mu.Unlock()

	// 新增一条索引记录。如已存在，则不动。
	for _, entry := range this.entries {
		if entry.Id != id {
			continue
		}
		entry.Timestamp = timestamp
		entry.Deleted = false
		if extFields != "" {
			entry.Extra = extFields
		}
		return this
	}

	// 新增
	this.entries = append(this.entries, &pb.IndexEntry{
		Seq:       this.nextSeq,
		Id:        id,
		Timestamp: timestamp,
		Extra:     extFields,
	})
	this.nextSeq++

	return this
}

// Index 从索引删除一条记录
func (this *Index) Remove(id string) *Index {
	this.mu.Lock()
	defer this.mu.Unlock()

	for i, entry := range this.entries {
		if entry.Id != id {
			continue
		}
		this.entries = append(
			this.entries[:i],
			this.entries[i+1:]...,
		)
		return this
	}

	return this
}

// Index 将一条记录标记为已删除
func (this *Index) MarkDeleted(id string, timestamp int64) *Index {
	this.mu.Lock()
	defer this.mu.Unlock()

	for _, entry := range this.entries {
		if entry.Id != id {
			continue
		}
		entry.Timestamp = timestamp
		entry.Deleted = true
		return this
	}

	return this
}

// Index 将改动后的index写回磁盘
func (this *Index) Commit() error {
	this.mu.Lock()
	defer this.mu.Unlock()
	return this.save()
}

// Index 返回所有有效记录
func (this *Index) List(offset int, limit int) ([]string, error) {
	this.mu.Lock()
	defer this.mu.Unlock()

	// 筛选非墓碑的记录
	var validEntries []*pb.IndexEntry
	for _, entry := range this.entries {
		if entry.Deleted {
			continue
		}
		validEntries = append(validEntries, entry)
	}

	// 排序
	sort.Slice(validEntries, func(i, j int) bool {
		return validEntries[i].Seq < validEntries[j].Seq
	})

	// 分页
	if offset >= len(validEntries) {
		return []string{}, nil
	}

	end := len(validEntries)
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}

	indexList := make([]string, end-offset)
	for i, entry := range validEntries[offset:end] {
		indexList[i] = entry.Id
	}

	return indexList, nil
}

// Index 返回有效记录数
func (this *Index) Count() int {
	this.mu.Lock()
	defer this.mu.Unlock()

	count := 0
	for _, entry := range this.entries {
		if entry.Deleted {
			continue
		}
		count++
	}
	return count
}

// 创建索引文件
func CreateIndex(dir string) (*Index, error) {
	path := filepath.Join(dir, INDEX_FILENAME)
	index := &Index{path: path}

	// 已存在，报错
	if err := index.getReadErr(); err == nil {
		return nil, fmt.Errorf("index %s already exists: %w", path, err)
	}

	index.entries = []*pb.IndexEntry{}
	index.nextSeq = 1

	// 保存失败，报错
	if err := index.save(); err != nil {
		return nil, fmt.Errorf("failed to save when create index: %w", err)
	}
	return index, nil
}

// 打开索引文件
func OpenIndex(dir string) (*Index, error) {
	path := filepath.Join(dir, INDEX_FILENAME)
	index := &Index{path: path}

	// 不存在，报错
	if err := index.getReadErr(); err != nil {
		return nil, fmt.Errorf("failed to open index %s: %w", path, err)
	}

	// 读取失败，报错
	if err := index.load(); err != nil {
		return nil, fmt.Errorf("open index: %w", err)
	}

	return index, nil
}

// 删除索引文件
func DeleteIndex(dir string) error {
	path := filepath.Join(dir, INDEX_FILENAME)
	index := &Index{path: path}
	return index.delete()
}
