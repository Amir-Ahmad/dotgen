package engine

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

type variants struct {
	delimiter string
	prefer    []string
}

func (p Plan) variants() (variants, error) {
	v := p.conf.Variants
	if v == nil {
		return variants{}, nil
	}
	if v.Delimiter == "" || strings.Contains(v.Delimiter, "/") || len(v.Prefer) == 0 {
		return variants{}, fmt.Errorf("variants require a filename delimiter and a non-empty prefer list")
	}
	result := variants{delimiter: v.Delimiter}
	for _, expr := range v.Prefer {
		id, err := p.interpolateString(expr)
		if err != nil {
			return variants{}, err
		}
		if id == "" || strings.Contains(id, v.Delimiter) || strings.Contains(id, "/") {
			return variants{}, fmt.Errorf("invalid variant identifier for %q", expr)
		}
		result.prefer = append(result.prefer, id)
	}
	return result, nil
}

func (p Plan) patterns(raw []string) ([]string, error) {
	var result []string
	for _, expr := range raw {
		pattern, err := p.interpolateString(expr)
		if err != nil {
			return nil, err
		}
		if pattern == "" || !doublestar.ValidatePattern(pattern) {
			return nil, fmt.Errorf("invalid glob %q", pattern)
		}
		result = append(result, pattern)
	}
	return result, nil
}

func matches(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if doublestar.MatchUnvalidated(pattern, path) {
			return true
		}
	}
	return false
}

type candidate struct {
	source, relative string
	rank             int
}

// Group by the logical relative path, before applying any template rules.
func (v variants) files(root string, exclude []string) ([]candidate, error) {
	best := map[string]candidate{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if matches(exclude, rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rank := len(v.prefer)
		if v.delimiter != "" {
			if name, id, found := strings.Cut(d.Name(), v.delimiter); found {
				rank = slices.Index(v.prefer, id)
				if rank < 0 {
					return nil
				}
				if !validName(name) {
					return fmt.Errorf("invalid variant filename %q", rel)
				}
				rel = filepath.Join(filepath.Dir(rel), name)
			}
		}
		if prev, ok := best[rel]; !ok || rank < prev.rank {
			best[rel] = candidate{path, rel, rank}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	files := make([]candidate, 0, len(best))
	for _, file := range best {
		files = append(files, file)
	}
	slices.SortFunc(files, func(a, b candidate) int { return strings.Compare(a.relative, b.relative) })
	return files, nil
}

func validName(name string) bool { return name != "" && name != "." && name != ".." }
