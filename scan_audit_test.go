package main

import (
	"context"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryReconciliation(t *testing.T) {
	for _, tc := range []struct{ files, folders, noise int }{{122, 16, 8}, {240, 22, 3}} {
		t.Run(fmt.Sprint(tc.files), func(t *testing.T) {
			src := filepath.Join(t.TempDir(), ".selected")
			for i := 0; i < tc.folders; i++ {
				if err := os.MkdirAll(filepath.Join(src, fmt.Sprint(i)), 0700); err != nil {
					t.Fatal(err)
				}
			}
			names := []string{"~$draft.docx", "Thumbs.db", "data.TMP", "desktop.ini", "._resource", "ehthumbs.db", ".DS_Store", ".~lock.test#"}
			for i := 0; i < tc.files; i++ {
				name := fmt.Sprintf("file-%d.txt", i)
				if i < tc.noise {
					name = names[i]
				}
				if err := os.WriteFile(filepath.Join(src, fmt.Sprint(i%tc.folders), name), []byte("record"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, filter := range []bool{false, true} {
				done, err := runScan(src, filepath.Join(t.TempDir(), "list.csv"), scanOptions{ExcludeSystem: filter, HashAlgorithm: hashAlgorithmBLAKE3})
				if err != nil {
					t.Fatal(err)
				}
				skipped := 0
				if filter {
					skipped = tc.noise
				}
				if int(done.files) != tc.files-skipped || int(done.directories) != tc.folders || int(done.audit.discovered) != tc.files || int(done.audit.omitted) != skipped || done.errors != 0 || len(readCSVRows(t, done.outputPath)) != tc.files-skipped+1 {
					t.Fatalf("filter %t, unexpected totals %+v", filter, done)
				}
				log, err := os.ReadFile(done.auditPath)
				if err != nil || strings.Count(string(log), "\n") != skipped+1 || strings.Contains(string(log), src) {
					t.Fatalf("audit mismatch %v %s", err, log)
				}
			}
		})
	}
}

func TestCompleteExclusionsAndReadFailures(t *testing.T) {
	src := t.TempDir()
	for i := 0; i < 14; i++ {
		if err := os.WriteFile(filepath.Join(src, fmt.Sprintf("%02d.tmp", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "blocked.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	done, err := runScan(src, filepath.Join(t.TempDir(), "list.csv"), scanOptions{ExcludeSystem: true, HashAlgorithm: hashAlgorithmSHA256, hashFileFn: func(context.Context, string, hashAlgorithm) (string, error) { return "", os.ErrPermission }})
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(done.auditPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(done.filteredSamples) != 8 || done.errors != 1 || done.audit.failed != 1 || done.audit.omitted != 14 || !strings.Contains(string(log), "13.tmp") || !strings.Contains(string(log), "blocked.txt") || !strings.Contains(buildScanReport(done), "INCOMPLETE") {
		t.Fatalf("missing audit details %s", log)
	}
}

func TestFolderFiltersAndReservedOutput(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, ".source")
	for _, dir := range []string{".hidden", "$RECYCLE.BIN", "visible"} {
		if err := os.MkdirAll(filepath.Join(src, dir), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, dir, "item.txt"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	output := filepath.Join(src, "inventory.csv")
	for _, folders := range []bool{false, true} {
		for _, on := range []bool{false, true} {
			d, e := runScan(src, output, scanOptions{ExcludeHidden: on, ExcludeSystem: on, FoldersOnly: folders})
			if e != nil {
				t.Fatal(e)
			}
			want := uint64(3)
			if on {
				want = 1
			}
			if d.directories != want || d.audit.pruned != 3-want || (!folders && d.files != want) {
				t.Fatalf("folders %v filters %v: %+v", folders, on, d)
			}
			if !scanArtifactName(output, filepath.Base(d.auditPath), false) {
				t.Fatal("audit must participate in overwrite checks")
			}
		}
	}
}

func TestInventoryAfterExcelConversion(t *testing.T) {
	src := t.TempDir()
	for _, name := range []string{"~$draft.docx", "keep.tmp", "desktop.ini", "regular.txt"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := runScan(src, filepath.Join(t.TempDir(), "inventory.csv"), scanOptions{CreateXLSX: true, DeleteCSV: true, HashAlgorithm: hashAlgorithmBLAKE3})
	if err != nil {
		t.Fatal(err)
	}
	if !d.csvDeleted || d.files != 4 || d.errors != 0 || d.filtered != 0 {
		t.Fatalf("unexpected result %+v", d)
	}
	b, err := excelize.OpenFile(d.xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	rows, err := b.GetRows("Sheet1")
	if err != nil || len(rows) != 5 {
		t.Fatalf("rows %d: %v", len(rows), err)
	}
	report, err := os.ReadFile(d.reportPath)
	if err != nil || !strings.Contains(string(report), "4 = 4 included + 0 skipped + 0 failed") {
		t.Fatalf("report %v: %s", err, report)
	}
}

func TestExclusionLogCancellation(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "list.csv")
	prior := scanAuditPath(out)
	if err := os.WriteFile(prior, []byte("previous audit"), 0600); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := runScanWithContext(ctx, src, out, scanOptions{hashFileFn: func(context.Context, string, hashAlgorithm) (string, error) { cancel(); return "", context.Canceled }})
	if err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
	b, err := os.ReadFile(prior)
	if err != nil || string(b) != "previous audit" {
		t.Fatal("cancellation lost prior exclusions log")
	}
}

func TestExclusionsCSVSurvivesExcelExport(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, name := range []string{"=a,b.tmp", "ok.txt", "blocked.txt"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := runScan(src, filepath.Join(dst, "list.csv"), scanOptions{ExcludeSystem: true, CreateXLSX: true, DeleteCSV: true, HashAlgorithm: hashAlgorithmSHA256, hashFileFn: func(_ context.Context, path string, _ hashAlgorithm) (string, error) {
		if filepath.Base(path) == "blocked.txt" {
			return "", os.ErrPermission
		}
		return "test", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	txt, err := os.ReadFile(d.auditPath)
	if err != nil {
		t.Fatal(err)
	}
	rows := readCSVRows(t, filepath.Join(dst, "list-exclusions.csv"))
	if len(rows) != 3 || strings.Join(rows[0], ",") != "Outcome,Relative path,Reason" {
		t.Fatal(rows)
	}
	want := map[string]string{"\t=a,b.tmp": "ending in .tmp", "blocked.txt": "Access was denied"}
	for _, row := range rows[1:] {
		reason, ok := want[row[1]]
		if !ok || !strings.Contains(row[2], reason) || !strings.Contains(string(txt), row[2]) {
			t.Fatal(row)
		}
		delete(want, row[1])
	}
	if len(want) != 0 || !d.csvDeleted {
		t.Fatal(d)
	}
}

func TestFolderAuditCSV(t *testing.T) {
	src := t.TempDir()
	if err := os.Mkdir(filepath.Join(src, ".hidden"), 0700); err != nil {
		t.Fatal(err)
	}
	d, err := runScan(src, filepath.Join(t.TempDir(), "folders.csv"), scanOptions{FoldersOnly: true, ExcludeHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	rows := readCSVRows(t, scanAuditCSVPath(d.auditPath))
	if len(rows) != 2 || rows[1][0] != "Skipped folder" || rows[1][1] != ".hidden" || !strings.Contains(rows[1][2], "start with a dot") {
		t.Fatal(rows)
	}
}
