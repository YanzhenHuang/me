package contact

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// A single field's value with sync metadata.
type FieldValue struct {
	Value     string `json:"value"`
	Timestamp int64  `json:"timestamp"` // Timestamp
	DeviceID  string `json:"device_id"` // Device ID
}

// A single contact record with field-level sync meta-data.
type Contact struct {
	ID     string                `json:"id"`
	Fields map[string]FieldValue `json:"fields"`
}

// Local Storage: One person, one JSON.
type Store struct {
	Dir string
}

// Creates a new Store object with a root dir.
func NewStore(dir string) *Store {
	os.MkdirAll(dir, 0o755)
	return &Store{Dir: dir}
}

// Merge two contacts field-by-field.
// Returns the merged result in a new address space.
// Field comparison method: First compare time, Then compare device ID.
func Merge(a, b *Contact) *Contact {

	// First make a full copy of contact a.
	out := &Contact{
		ID:     a.ID,
		Fields: map[string]FieldValue{}, // Empty yet...
	}

	for k, av := range a.Fields {
		out.Fields[k] = av
	}

	// Then, compare existing fields that are in out
	// with contact b's output.
	for k, bv := range b.Fields {
		av, exists := out.Fields[k]
		if !exists ||
			bv.Timestamp > av.Timestamp ||
			(bv.Timestamp == av.Timestamp && bv.DeviceID > av.DeviceID) {
			out.Fields[k] = bv
		}
	}

	return out
}

// Save a contact: Create/Update a stored contact.
func (s *Store) Save(c *Contact) error {
	b, _ := json.MarshalIndent(c, "", "	")
	return os.WriteFile(filepath.Join(s.Dir, c.ID+".json"), b, 0o644)
}

// Reads all contacts from the store directory.
func (s *Store) Load() ([]*Contact, error) {
	// File IO
	entries, loadErr := os.ReadDir(s.Dir)
	if loadErr != nil {
		return nil, loadErr
	}

	// Contact
	var out []*Contact
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			continue
		}

		var c Contact
		if json.Unmarshal(b, &c) == nil {
			out = append(out, &c)
		}
	}

	return out, nil
}
