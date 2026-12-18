package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDriveRootOutputWindows(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "sample.txt"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dst, "F:-content-list-2026-12-18T18-02-59.csv")
	if _, err := runScan(src, output, scanOptions{}); err == nil || !strings.Contains(err.Error(), "invalid Windows output filename") {
		t.Fatalf("bad filename error = %v", err)
	}
	output = filepath.Join(dst, "F-content-list-2026-12-18T18-02-59.csv")
	if _, err := runScan(src, output, scanOptions{CreateXLSX: true, DeleteCSV: true}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{scanAuditPath(output), scanReportPath(output), strings.TrimSuffix(output, ".csv") + "-001.xlsx"} {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
}
