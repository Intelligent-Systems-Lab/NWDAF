//go:build ignore

// structure_check fails when a Go file exceeds the line limit in
// structure-check.json without a matching exception, or when an exception no
// longer applies. Run it from the repository root: go run scripts/structure_check.go
package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type exception struct {
	Path     string `json:"path"`
	MaxLines int    `json:"maxLines"`
	Reason   string `json:"reason"`
}

type config struct {
	MaxLines     int         `json:"maxLines"`
	MaxTestLines int         `json:"maxTestLines"`
	Exceptions   []exception `json:"exceptions"`
}

var generated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

func main() {
	var cfg config
	data, err := os.ReadFile("structure-check.json")
	if err == nil {
		err = json.Unmarshal(data, &cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "structure-check:", err)
		os.Exit(2)
	}

	lines := map[string]int{} // checked (non-generated) files
	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "bin" || d.Name() == "vendor") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if generated.Match(content) {
			return nil
		}
		n := strings.Count(string(content), "\n")
		if len(content) > 0 && content[len(content)-1] != '\n' {
			n++
		}
		lines[filepath.ToSlash(path)] = n
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "structure-check:", err)
		os.Exit(2)
	}

	limitOf := func(path string) int {
		if strings.HasSuffix(path, "_test.go") {
			return cfg.MaxTestLines
		}
		return cfg.MaxLines
	}
	allowed := map[string]exception{}
	var problems []string
	for _, e := range cfg.Exceptions {
		n, ok := lines[e.Path]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: exception is stale, the file no longer exists or is generated", e.Path))
		case n <= limitOf(e.Path):
			problems = append(problems, fmt.Sprintf("%s: exception is stale, %d lines is within the limit %d", e.Path, n, limitOf(e.Path)))
		default:
			allowed[e.Path] = e
		}
	}
	for path, n := range lines {
		if n <= limitOf(path) {
			continue
		}
		e, ok := allowed[path]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: %d lines exceeds the limit %d", path, n, limitOf(path)))
		case n > e.MaxLines:
			problems = append(problems, fmt.Sprintf("%s: %d lines exceeds its exception ceiling %d", path, n, e.MaxLines))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		fmt.Fprintln(os.Stderr, strings.Join(problems, "\n"))
		os.Exit(1)
	}
}
