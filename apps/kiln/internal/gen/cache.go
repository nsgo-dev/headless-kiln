package gen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// SHA256Hex is the hex SHA-256 of data.
func SHA256Hex(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// RequestKey content-addresses a billed request: the hash of everything that decides its result (provider, endpoint, model, parameters, prompt and the hashes of input images), never the key.
func RequestKey(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // the request descriptions are plain data
	}
	return SHA256Hex(data)
}

// Cache keeps every paid result under <user cache dir>/kiln/gen/<key>, so a rerun of the same request costs nothing, and a submitted job's id until it finishes, so a run interrupted while waiting resumes the job instead of paying for a new one.
type Cache struct {
	Dir string
}

// DefaultCache is under the user cache directory; without one caching is off.
func DefaultCache() *Cache {
	if dir, err := os.UserCacheDir(); err == nil {
		return &Cache{Dir: filepath.Join(dir, "kiln", "gen")}
	}
	return &Cache{}
}

// Entry is one cached result.
type Entry struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	RequestID     string `json:"requestId,omitempty"`
	JobID         string `json:"jobId,omitempty"`
	RevisedPrompt string `json:"revisedPrompt,omitempty"`
	Created       string `json:"created"`
	// Cost is what the provider says the result cost, such as "30 credits (0.30 USD)".
	Cost string `json:"cost,omitempty"`
	// File is the result's name inside the entry, and SHA256 its hash.
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

func (c *Cache) dir(key string) string { return filepath.Join(c.Dir, key[:2], key) }

// Load returns the entry for key and its file's bytes, or nil when there is none or its file no longer matches.
func (c *Cache) Load(key string) (*Entry, []byte) {
	if c == nil || c.Dir == "" {
		return nil, nil
	}
	d := c.dir(key)
	raw, err := os.ReadFile(filepath.Join(d, "entry.json"))
	if err != nil {
		return nil, nil
	}
	var e Entry
	if json.Unmarshal(raw, &e) != nil || e.File == "" || filepath.Base(e.File) != e.File {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(d, e.File))
	if err != nil || SHA256Hex(data) != e.SHA256 {
		return nil, nil
	}
	return &e, data
}

// Store records the result for key; the entry is written last, so an interrupted store leaves no entry.
func (c *Cache) Store(key string, e Entry, data []byte) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	d := c.dir(key)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	e.SHA256 = SHA256Hex(data)
	if err := writeFileAtomic(filepath.Join(d, e.File), data); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(d, "entry.json"), raw); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(d, "job.json"))
	return nil
}

// Job is a submitted job whose result is not in yet.
type Job struct {
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	ID        string `json:"id"`
	RequestID string `json:"requestId,omitempty"`
	Submitted string `json:"submitted"`
}

// jobLifetime is how long TokenHub keeps a job id; an older pending job is resubmitted. Tripo keeps a task's files for 7 days (https://developers.tripo3d.ai/en/docs/task-lifecycle.md).
const (
	jobLifetime      = 24 * time.Hour
	tripoJobLifetime = 7 * 24 * time.Hour
)

// PendingJob returns the job submitted for key that may still be fetched, or nil.
func (c *Cache) PendingJob(key string, now time.Time) *Job {
	if c == nil || c.Dir == "" {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(c.dir(key), "job.json"))
	if err != nil {
		return nil
	}
	var j Job
	if json.Unmarshal(raw, &j) != nil || j.ID == "" {
		return nil
	}
	life := jobLifetime
	if j.Provider == Tripo {
		life = tripoJobLifetime
	}
	if t, err := time.Parse(time.RFC3339, j.Submitted); err != nil || now.Sub(t) > life {
		return nil
	}
	return &j
}

// SetPendingJob records a submitted job before kiln waits for it.
func (c *Cache) SetPendingJob(key string, j Job) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	d := c.dir(key)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(d, "job.json"), raw)
}

// ClearPendingJob forgets a job that failed, so the next run submits afresh.
func (c *Cache) ClearPendingJob(key string) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	err := os.Remove(filepath.Join(c.dir(key), "job.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
