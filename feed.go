package eventlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// CursorFormat is the cursor file format eventlog writes and reads.
const CursorFormat = 1

// Cursor is where a feed reader stopped: per log ref, the tip last read and
// how many events were delivered from it. It is opaque to callers: they load
// it, hand it to a feed reader and save what comes back.
type Cursor struct {
	Format int               `json:"format"`
	Logs   map[string]LogPos `json:"logs"`
}

// LogPos is one log's place in a Cursor.
type LogPos struct {
	Tip   string `json:"tip"`
	Count int    `json:"count"`
}

// NewCursor returns a cursor that has read nothing: every log is new to it.
func NewCursor() *Cursor {
	return &Cursor{Format: CursorFormat, Logs: map[string]LogPos{}}
}

// LoadCursor reads the cursor at path. A file that does not exist returns
// nil and no error.
func LoadCursor(path string) (*Cursor, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read cursor: %w", err)
	}
	var c Cursor
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("read cursor %s: %w", path, err)
	}
	if c.Format != CursorFormat {
		return nil, fmt.Errorf("read cursor %s: format %d is not one this rig reads", path, c.Format)
	}
	if c.Logs == nil {
		c.Logs = map[string]LogPos{}
	}
	return &c, nil
}

// Save writes the cursor to path through a temporary file and a rename, so a
// reader never sees half of it.
func (c *Cursor) Save(path string) error {
	b, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("write cursor: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("write cursor: %w", err)
	}
	tmp := f.Name()
	_, werr := f.Write(append(b, '\n'))
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp)
		if werr == nil {
			werr = cerr
		}
		return fmt.Errorf("write cursor: %w", werr)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("write cursor: %w", err)
	}
	return nil
}
