package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"atools/internal/version"
)

func main() {
	file := flag.String("file", "VERSION", "path to the single-source VERSION file")
	checkOnly := flag.Bool("check", false, "validate the VERSION file without modifying it")
	dryRun := flag.Bool("dry-run", false, "print the next version without writing it")
	dateFlag := flag.String("date", "", "override target date in YYYY-MM-DD format (defaults to local today)")
	flag.Parse()

	raw, err := os.ReadFile(*file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", *file, err)
		os.Exit(1)
	}
	current := strings.TrimSpace(string(raw))

	if *checkOnly {
		if _, err := version.Parse(current); err != nil {
			fmt.Fprintf(os.Stderr, "invalid %s: %v\n", *file, err)
			os.Exit(1)
		}
		fmt.Println(current)
		return
	}

	now := time.Now()
	if *dateFlag != "" {
		parsed, err := time.ParseInLocation("2006-01-02", *dateFlag, time.Local)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid -date %q (expected YYYY-MM-DD): %v\n", *dateFlag, err)
			os.Exit(1)
		}
		now = parsed
	}

	next, err := version.Next(current, now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "compute next version: %v\n", err)
		os.Exit(1)
	}

	if *dryRun {
		fmt.Println(next)
		return
	}

	if err := writeAtomic(*file, []byte(next+"\n")); err != nil {
		fmt.Fprintf(os.Stderr, "write %s: %v\n", *file, err)
		os.Exit(1)
	}
	if current != "" {
		fmt.Printf("%s -> %s\n", current, next)
	} else {
		fmt.Println(next)
	}
}

func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".version-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}
