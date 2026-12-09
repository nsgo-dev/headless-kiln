package assets

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// Objaverse is Objaverse 1.0 (https://huggingface.co/datasets/allenai/objaverse): about 800,000 Sketchfab models as .glb, each under its own Creative Commons licence, with the dataset as a whole under ODC-By 1.0. Its annotations come in 160 gzipped shards of about 3.6 MB; search indexes them lazily into the cache, a few new shards per search, and says how much it has covered.
type Objaverse struct{}

const (
	objaverseHF = "https://huggingface.co/datasets/allenai/objaverse"
	// objaverseTree lists the metadata shards.
	objaverseTree = "https://huggingface.co/api/datasets/allenai/objaverse/tree/main/metadata"
	// objaverseNewShards is how many shards one search may download.
	objaverseNewShards = 4
	// maxShardBytes caps one compressed shard and what it expands to.
	maxShardBytes = 64 << 20
)

func (Objaverse) About() About {
	return About{
		Name: "objaverse", Title: "Objaverse", Types: []Type{Model},
		Licenses: "per object: CC0, CC-BY, CC-BY-SA; NC with -include-nc-nd; dataset ODC-By 1.0",
		Terms:    objaverseHF,
	}
}

// objEntry is one object of the compact index kiln keeps per shard.
type objEntry struct {
	UID     string `json:"u"`
	Name    string `json:"n"`
	Tags    string `json:"t,omitempty"`
	License string `json:"l"`
	Author  string `json:"a,omitempty"`
	Profile string `json:"p,omitempty"`
	Faces   int    `json:"f,omitempty"`
	Thumb   string `json:"i,omitempty"`
}

var shardName = regexp.MustCompile(`^metadata/(\d{3}-\d{3})\.json\.gz$`)

// shards lists the shard names, such as 000-023, in order.
func (Objaverse) shards(ctx context.Context, c *Client) ([]string, error) {
	var list []struct {
		Path string `json:"path"`
	}
	if err := c.getJSON(ctx, objaverseTree, nil, true, &list); err != nil {
		return nil, err
	}
	var out []string
	for _, e := range list {
		if m := shardName.FindStringSubmatch(e.Path); m != nil {
			out = append(out, m[1])
		}
	}
	return out, nil
}

// memShards holds indexes when there is no cache directory.
var memShards sync.Map

func (o Objaverse) indexPath(c *Client, shard string) string {
	if c.CacheDir == "" {
		return ""
	}
	return filepath.Join(c.CacheDir, "objaverse", shard+".json")
}

// cached returns a shard's index if it is already there.
func (o Objaverse) cached(c *Client, shard string) ([]objEntry, bool) {
	if p := o.indexPath(c, shard); p != "" {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, false
		}
		var idx []objEntry
		return idx, json.Unmarshal(data, &idx) == nil
	}
	v, ok := memShards.Load(shard)
	if !ok {
		return nil, false
	}
	return v.([]objEntry), true
}

// fetchShard downloads a shard, keeps only what search needs and caches that.
func (o Objaverse) fetchShard(ctx context.Context, c *Client, shard string) ([]objEntry, error) {
	resp, err := c.do(ctx, objaverseHF+"/resolve/main/metadata/"+shard+".json.gz", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	zr, err := gzip.NewReader(io.LimitReader(resp.Body, maxShardBytes))
	if err != nil {
		return nil, fmt.Errorf("objaverse shard %s: %w", shard, err)
	}
	var raw map[string]sfModel
	if err := json.NewDecoder(io.LimitReader(zr, 8*maxShardBytes)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("objaverse shard %s: %w", shard, err)
	}
	idx := make([]objEntry, 0, len(raw))
	for uid, m := range raw {
		a := m.asset("objaverse", "", 0)
		var tags []string
		for _, t := range m.Tags {
			tags = append(tags, t.Name)
		}
		idx = append(idx, objEntry{UID: uid, Name: m.Name, Tags: strings.Join(tags, " "), License: a.License, Author: a.Author, Profile: m.User.ProfileURL, Faces: m.FaceCount, Thumb: a.Thumbnail})
	}
	if p := o.indexPath(c, shard); p != "" {
		data, err := json.Marshal(idx)
		if err != nil {
			return nil, err
		}
		if err := writeAtomic(p, data); err != nil {
			return nil, err
		}
	} else {
		memShards.Store(shard, idx)
	}
	return idx, nil
}

func (Objaverse) asset(shard string, e *objEntry, rank int) Asset {
	page := "https://sketchfab.com/3d-models/" + e.UID
	credit := e.Author
	if e.Profile != "" {
		credit += " (" + e.Profile + ")"
	}
	return Asset{
		Source: "objaverse", ID: e.UID, Name: e.Name, Type: Model, License: e.License, Author: e.Author,
		Polycount: e.Faces, Thumbnail: e.Thumb, Page: page,
		Attribution: attribution(e.Name, page, credit, "Objaverse (ODC-By 1.0)", e.License),
		rank:        rank, extra: shard,
	}
}

// ShardNote says how much of Objaverse a search covered, for the search's warnings.
type ShardNote struct{ Searched, Total int }

func (n *ShardNote) Error() string {
	return fmt.Sprintf("searched %d of %d metadata shards; search again to cover more", n.Searched, n.Total)
}

// Search scans every cached shard and, while it has fewer matches than asked, downloads a few more. When shards remain unread it returns its results with a *ShardNote.
func (o Objaverse) Search(ctx context.Context, c *Client, q Query) ([]Asset, error) {
	if q.Type != "" && q.Type != Model {
		return nil, nil
	}
	shards, err := o.shards(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []Asset
	scan := func(shard string, idx []objEntry) {
		for i := range idx {
			e := &idx[i]
			if q.Allowed(e.License) && matches(q.Words, e.Name, e.Tags) {
				out = append(out, o.asset(shard, e, nameScore(q.Words, e.Name)))
			}
		}
	}
	var missing []string
	for _, s := range shards {
		if idx, ok := o.cached(c, s); ok {
			scan(s, idx)
		} else {
			missing = append(missing, s)
		}
	}
	fetched := 0
	for _, s := range missing {
		if len(out) >= q.Limit || fetched == objaverseNewShards {
			break
		}
		idx, err := o.fetchShard(ctx, c, s)
		if err != nil {
			return out, err
		}
		fetched++
		scan(s, idx)
	}
	sortAssets(out)
	if left := len(missing) - fetched; left > 0 {
		return out, &ShardNote{Searched: len(shards) - left, Total: len(shards)}
	}
	return out, nil
}

// find returns the entry and shard of uid among the cached shards, or reads the object path index to learn its shard.
func (o Objaverse) find(ctx context.Context, c *Client, uid string) (*objEntry, string, error) {
	shards, err := o.shards(ctx, c)
	if err != nil {
		return nil, "", err
	}
	look := func(s string, idx []objEntry) *objEntry {
		for i := range idx {
			if idx[i].UID == uid {
				return &idx[i]
			}
		}
		return nil
	}
	for _, s := range shards {
		if idx, ok := o.cached(c, s); ok {
			if e := look(s, idx); e != nil {
				return e, s, nil
			}
		}
	}
	shard, err := o.shardOf(ctx, c, uid)
	if err != nil {
		return nil, "", err
	}
	idx, ok := o.cached(c, shard)
	if !ok {
		if idx, err = o.fetchShard(ctx, c, shard); err != nil {
			return nil, "", err
		}
	}
	if e := look(shard, idx); e != nil {
		return e, shard, nil
	}
	return nil, "", fmt.Errorf("objaverse has no object %q", uid)
}

// shardOf reads object-paths.json.gz (about 20 MB, cached) for the glbs/<shard>/ folder of uid.
func (o Objaverse) shardOf(ctx context.Context, c *Client, uid string) (string, error) {
	r := Remote{Path: "object-paths.json.gz", URL: objaverseHF + "/resolve/main/object-paths.json.gz"}
	budget := int64(maxShardBytes)
	tmp, err := os.MkdirTemp("", "kiln-objaverse-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	p, err := c.fetch(ctx, cacheKey("objaverse", "object-paths"), r, tmp, &budget)
	if err != nil {
		return "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	var paths map[string]string
	if err := json.NewDecoder(io.LimitReader(zr, 8*maxShardBytes)).Decode(&paths); err != nil {
		return "", err
	}
	if m := regexp.MustCompile(`^glbs/(\d{3}-\d{3})/`).FindStringSubmatch(paths[uid]); m != nil {
		return m[1], nil
	}
	return "", fmt.Errorf("objaverse has no object %q", uid)
}

func (o Objaverse) Info(ctx context.Context, c *Client, id string) (*Asset, error) {
	e, shard, err := o.find(ctx, c, id)
	if err != nil {
		return nil, err
	}
	a := o.asset(shard, e, 0)
	return &a, nil
}

func (o Objaverse) Files(ctx context.Context, c *Client, a *Asset, r Request) ([]Remote, error) {
	if a.extra == "" {
		return nil, errors.New("objaverse: unknown shard")
	}
	return []Remote{{Path: a.ID + ".glb", URL: objaverseHF + "/resolve/main/glbs/" + a.extra + "/" + a.ID + ".glb"}}, nil
}
