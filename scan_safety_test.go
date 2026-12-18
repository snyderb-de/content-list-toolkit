package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
)

func TestScanSourceAliasAndInTreeOutput(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "input.txt"), []byte("input"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(source, alias); err != nil {
		t.Skip(err)
	}
	output := filepath.Join(alias, "report.csv")
	if err := os.WriteFile(filepath.Join(source, "report-002.csv"), []byte("old output"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		done, err := runScan(alias, output, scanOptions{HashAlgorithm: hashAlgorithmOff})
		if err != nil {
			t.Fatal(err)
		}
		rows := readCSVRows(t, done.outputPath)
		if done.files != 1 || len(rows) != 2 || rows[1][0] != "input.txt" {
			t.Fatalf("expected only the input file, got %v", rows)
		}
	}
}

func TestCancelDuringScanPreservesExistingPart(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "input.txt"), []byte("input"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "report.csv")
	part := csvOutputPathForPart(output, 1)
	if err := os.WriteFile(part, []byte("prior result"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := runScanWithContext(ctx, source, output, scanOptions{hashFileFn: func(context.Context, string, hashAlgorithm) (string, error) {
		cancel()
		return "", context.Canceled
	}})
	if err != context.Canceled {
		t.Fatalf("expected canceled, got %v", err)
	}
	if b, err := os.ReadFile(part); err != nil || string(b) != "prior result" {
		t.Fatalf("prior result lost: %q %v", b, err)
	}
}

func TestCanceledCountPreservesExistingFile(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "report.csv")
	if err := os.WriteFile(output, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runScanWithContext(ctx, source, output, scanOptions{}); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil || string(data) != "keep me" {
		t.Fatalf("preexisting file changed: %q, %v", data, err)
	}
}

func TestOverwriteCheckIncludesGeneratedXLSXAndReport(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, "report.csv")
	options := ScanOptions{SourceDir: root, OutputDir: root, OutputFile: "report.csv", CreateXLSX: true, DeleteCSV: true}
	app := newApp(root)
	for _, artifact := range []string{
		filepath.Join(root, "report-001.xlsx"),
		filepath.Join(root, "report-002.xlsx"),
		filepath.Join(root, "report-1000.csv"),
		filepath.Join(root, "report-report.txt"),
		filepath.Join(root, "report-exclusions.txt"),
		filepath.Join(root, "report-exclusions.csv"),
	} {
		if err := os.WriteFile(artifact, []byte("previous result"), 0o644); err != nil {
			t.Fatal(err)
		}
		if !app.CheckOutputExists(options) {
			t.Fatalf("GUI did not warn for %s", artifact)
		}
		if exists, err := ensureOutputPath(output, true); err != nil || !exists {
			t.Fatalf("TUI did not warn for %s: exists=%v err=%v", artifact, exists, err)
		}
		if err := os.Remove(artifact); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTUIScanOptionsKeepFolderDepth(t *testing.T) {
	m := model{foldersOnly: true}
	m.depthInput = textinput.New()
	m.depthInput.SetValue("2")
	options := m.currentScanOptions(nil)
	if options.FolderDepth != 2 || !options.FoldersOnly {
		t.Fatalf("folder-only options lost their depth: %+v", options)
	}
}

func TestPublishScanArtifactsRollsBackEarlierReplacements(t *testing.T) {
	dir := t.TempDir()
	stage := t.TempDir()
	first := filepath.Join(dir, "report-001.csv")
	second := filepath.Join(dir, "report-002.csv")
	if err := os.WriteFile(first, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, filepath.Base(first)), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishScanArtifacts(context.Background(), stage, []string{first, second}); err == nil {
		t.Fatal("publishing with a missing staged part succeeded")
	}
	data, err := os.ReadFile(first)
	if err != nil || string(data) != "previous" {
		t.Fatalf("previous output was not restored: %q, %v", data, err)
	}
}
