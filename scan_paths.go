package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const scanStagePrefix = ".clg-scan-"

func resolveScanSource(sourceDir string) (string, error) {
	if strings.TrimSpace(sourceDir) == "" {
		return "", fmt.Errorf("source folder is required")
	}
	absolute, err := filepath.Abs(sourceDir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("source folder: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("source folder: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("source path is not a folder: %s", sourceDir)
	}
	return resolved, nil
}

func scanReportPath(outputPath string) string {
	return strings.TrimSuffix(outputPath, filepath.Ext(outputPath)) + "-report.txt"
}

func scanXLSXPath(csvPath string) string {
	return strings.TrimSuffix(csvPath, filepath.Ext(csvPath)) + ".xlsx"
}

// scanArtifactName recognizes the numbered output family without requiring
// earlier parts to exist. Fold case conservatively for case-insensitive volumes.
func scanArtifactName(outputPath, name string, createXLSX bool) bool {
	if strings.EqualFold(name, filepath.Base(scanReportPath(outputPath))) || strings.EqualFold(name, filepath.Base(scanAuditPath(outputPath))) || strings.EqualFold(name, filepath.Base(scanAuditCSVPath(scanAuditPath(outputPath)))) {
		return true
	}
	name = strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(outputPath))
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(outputPath), filepath.Ext(outputPath)))
	digits, ok := strings.CutPrefix(name, stem+"-")
	if !ok {
		return false
	}
	if createXLSX && strings.HasSuffix(digits, ".xlsx") {
		ext = ".xlsx"
	}
	digits, ok = strings.CutSuffix(digits, ext)
	if !ok || len(digits) < 3 {
		return false
	}
	part, err := strconv.Atoi(digits)
	return err == nil && part > 0 && fmt.Sprintf("%03d", part) == digits
}

func scanOutputExists(outputPath string, createXLSX bool) bool {
	entries, err := os.ReadDir(filepath.Dir(outputPath))
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	for _, entry := range entries {
		if scanArtifactName(outputPath, entry.Name(), createXLSX) {
			return true
		}
	}
	return false
}

func scanOutputFilter(outputPath, stageDir string, additionalOutputs, exactOutputs []string) (func(string, os.DirEntry) bool, error) {
	stageInfo, err := os.Stat(stageDir)
	if err != nil {
		return nil, err
	}
	outputDir := filepath.Dir(outputPath)
	outputInfo, err := os.Stat(outputDir)
	if err != nil {
		return nil, err
	}

	return func(path string, entry os.DirEntry) bool {
		if entry.IsDir() {
			if !strings.HasPrefix(entry.Name(), scanStagePrefix) {
				return false
			}
			info, err := entry.Info()
			return err == nil && os.SameFile(info, stageInfo)
		}
		name := entry.Name()
		matches := scanArtifactName(outputPath, name, true)
		for _, extra := range additionalOutputs {
			matches = matches || scanArtifactName(extra, name, true)
		}
		for _, extra := range exactOutputs {
			matches = matches || strings.EqualFold(filepath.Base(extra), name)
		}
		if !matches {
			return false
		}
		parent, err := os.Stat(filepath.Dir(path))
		return err == nil && os.SameFile(parent, outputInfo)
	}, nil
}

// publishScanArtifacts checks every destination before the first replacement.
// Backups allow an ordinary publish failure to roll back earlier replacements.
// This short commit phase finishes once it starts, even if Cancel is pressed.
func publishScanArtifacts(ctx context.Context, stageDir string, destinations []string) error {
	type replacement struct{ dest, staged, backup string }
	pending := make([]replacement, 0, len(destinations))
	for i, dest := range destinations {
		item := replacement{dest: dest, staged: filepath.Join(stageDir, filepath.Base(dest))}
		info, err := os.Lstat(dest)
		if err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("scan output is not a regular file: %s", dest)
			}
			item.backup = filepath.Join(stageDir, fmt.Sprintf("previous-%d", i))
			if err := backupScanArtifact(ctx, dest, item.backup, info.Mode().Perm()); err != nil {
				return fmt.Errorf("preserve previous output %s: %w", dest, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		pending = append(pending, item)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, item := range pending {
		if err := os.Rename(item.staged, item.dest); err != nil {
			for j := i - 1; j >= 0; j-- {
				previous := pending[j]
				var restoreErr error
				if previous.backup != "" {
					restoreErr = os.Rename(previous.backup, previous.dest)
				} else {
					restoreErr = os.Remove(previous.dest)
				}
				if restoreErr != nil {
					err = errors.Join(err, fmt.Errorf("restore %s: %w", previous.dest, restoreErr))
				}
			}
			return err
		}
	}
	return nil
}

// Prefer a hard link to retain metadata without copying large reports. Some
// removable volumes and network shares only support regular file copies.
func backupScanArtifact(ctx context.Context, src, dst string, mode os.FileMode) error {
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if err == io.EOF {
			return out.Close()
		}
		if err != nil {
			return err
		}
	}
}
