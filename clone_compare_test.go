package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestCompareRejectsIncompleteScans(t *testing.T) {
	root := t.TempDir()
	diff := filepath.Join(root, "diff.csv")
	_, err := compareScanOutputs(context.Background(), scanDoneMsg{errors: 1}, scanDoneMsg{}, diff, filepath.Join(root, "report.txt"), false, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "incomplete scans") {
		t.Fatalf("incomplete scan was compared: %v", err)
	}
	if _, err := os.Stat(diff); !os.IsNotExist(err) {
		t.Fatalf("incomplete comparison wrote a diff: %v", err)
	}
}

func TestCompareMatchesCommonPathAcrossWalkOrder(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	for _, dir := range []string{filepath.Join(a, "a"), b} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, contents := range map[string]string{
		filepath.Join(a, "a", "x.txt"): "only A",
		filepath.Join(a, "a.txt"):      "same",
		filepath.Join(b, "a.txt"):      "same",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	aScan, err := runScan(a, filepath.Join(root, "a.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	bScan, err := runScan(b, filepath.Join(root, "b.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	result, err := compareScanOutputs(context.Background(), aScan, bScan, filepath.Join(root, "diff.csv"), filepath.Join(root, "diff.txt"), false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.movedFiles != 0 || result.missingNoMatch != 1 || result.differences != 1 {
		t.Fatalf("common a.txt path was misclassified: %+v", result)
	}
}

func TestPDFSoftCompareRejectsDifferentContent(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")
	for _, dir := range []string{filepath.Join(a, "one"), filepath.Join(b, "two")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	suffix := bytes.Repeat([]byte("Z"), 2048)
	for path, prefix := range map[string]string{
		filepath.Join(a, "one", "report.pdf"): "A-pdf-content",
		filepath.Join(b, "two", "report.pdf"): "B-pdf-content",
	} {
		if err := os.WriteFile(path, append([]byte(prefix), suffix...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	aScan, err := runScan(a, filepath.Join(root, "a.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	bScan, err := runScan(b, filepath.Join(root, "b.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	result, err := compareScanOutputs(context.Background(), aScan, bScan, filepath.Join(root, "diff.csv"), filepath.Join(root, "diff.txt"), true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.verdict != verdictNotAClone || result.metadataOnlyDiffs != 0 {
		t.Fatalf("different PDF content accepted as metadata-only: %+v", result)
	}

	// A document ID change in the tail remains the intended soft-match case.
	prefix := bytes.Repeat([]byte("same content"), 300)
	idA := append(bytes.Clone(prefix), []byte("/ID[<aabb><ccdd>]")...)
	idB := append(bytes.Clone(prefix), []byte("/ID[<eeff><0011>]")...)
	pathA := filepath.Join(a, "one", "report.pdf")
	pathB := filepath.Join(b, "two", "report.pdf")
	if err := os.WriteFile(pathA, idA, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, idB, 0o644); err != nil {
		t.Fatal(err)
	}
	if !pdfSoftMatch(context.Background(), pathA, pathB) {
		t.Fatal("PDFs differing only by document ID did not soft-match")
	}
}

func TestCloneCancelAndResumeCanRace(t *testing.T) {
	for range 100 {
		a := newApp("")
		ctx, cancel := context.WithCancel(context.Background())
		if !a.beginClone(cancel) {
			t.Fatal("could not start clone")
		}
		if a.beginClone(func() {}) {
			t.Fatal("overlapping clone was accepted")
		}
		a.setCloneDriveBCh(make(chan string, 1))
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); _ = a.ResumeCloneWithDriveB("drive-b") }()
		go func() { defer wg.Done(); a.CancelCloneCompare() }()
		wg.Wait()
		if ctx.Err() != context.Canceled {
			t.Fatal("clone was not canceled")
		}
	}
}

func TestCancelDuringCloneDiffPreservesPreviousReport(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, dir := range []string{a, b} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(a, "only-a.txt"), []byte("input"), 0600); err != nil {
		t.Fatal(err)
	}
	scanA, err := runScan(a, filepath.Join(root, "a.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	scanB, err := runScan(b, filepath.Join(root, "b.csv"), scanOptions{HashAlgorithm: hashAlgorithmSHA256})
	if err != nil {
		t.Fatal(err)
	}
	report, diff := filepath.Join(root, "clone.txt"), filepath.Join(root, "clone.csv")
	for _, path := range []string{report, diff} {
		if err := os.WriteFile(path, []byte("prior"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = compareScanOutputs(ctx, scanA, scanB, diff, report, false, nil, func(DiffRowPayload) { cancel() })
	if err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	for _, path := range []string{report, diff} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "prior" {
			t.Fatalf("previous output changed: %s %q %v", path, data, err)
		}
	}
}
