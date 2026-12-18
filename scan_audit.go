package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func scanAuditPath(output string) string {
	return strings.TrimSuffix(output, filepath.Ext(output)) + "-exclusions.txt"
}

func scanAuditCSVPath(logPath string) string {
	return strings.TrimSuffix(logPath, ".txt") + ".csv"
}

type auditTotals struct {
	discovered, omitted, failed, pruned, walkErrors uint64
}

// The walker and hash results share a bounded writer. No path list is retained
// in memory beyond the short preview. Publish with the other staged outputs.
type scanAudit struct {
	mu       sync.Mutex
	source   string
	file     *os.File
	out      *bufio.Writer
	csvFile  *os.File
	rows     *csv.Writer
	writeErr error
	totals   auditTotals
}

func newScanAudit(source, path string) (*scanAudit, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	cf, err := os.OpenFile(scanAuditCSVPath(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		f.Close()
		return nil, err
	}
	a := &scanAudit{source: source, file: f, out: bufio.NewWriter(f), csvFile: cf, rows: csv.NewWriter(cf)}
	a.writeErr = a.rows.Write([]string{"Outcome", "Relative path", "Reason"})
	fmt.Fprintln(a.out, "Outcome\tRelative path (quoted)\tReason")
	return a, nil
}

func (a *scanAudit) record(path, outcome, reason string) string {
	rel, err := filepath.Rel(a.source, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	rel = filepath.ToSlash(rel)
	a.mu.Lock()
	defer a.mu.Unlock()
	switch outcome {
	case "Skipped file":
		a.totals.omitted++
	case "File error":
		a.totals.failed++
	case "Skipped folder":
		a.totals.pruned++
	case "Traversal error":
		a.totals.walkErrors++
	}
	fmt.Fprintf(a.out, "%s\t%q\t%s\n", outcome, rel, reason)
	if a.writeErr == nil {
		a.writeErr = a.rows.Write(spreadsheetSafeRow([]string{outcome, rel, reason}))
	}
	return rel + " -> " + reason
}

func auditError(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "Access was denied. Check that you have permission to read this item."
	case errors.Is(err, os.ErrNotExist):
		return "This item could not be found. It may have moved or been deleted during the scan."
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return "The scan could not read this item. Details: " + strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\n", " "), "\r", " ")
}

func (a *scanAudit) close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.rows.Flush()
	return errors.Join(a.writeErr, a.rows.Error(), a.csvFile.Close(), a.out.Flush(), a.file.Close())
}

func (d scanDoneMsg) auditLines() []string {
	lines := []string{
		fmt.Sprintf("Exclusions log: %s", filepath.Base(d.auditPath)),
		fmt.Sprintf("Exclusions CSV: %s", filepath.Base(scanAuditCSVPath(d.auditPath))),
		fmt.Sprintf("Exclude dot-prefixed names: %s", onOff(d.excludeHidden)),
		fmt.Sprintf("Exclude OS and temporary items: %s", onOff(d.excludeSystem)),
		fmt.Sprintf("Folders skipped (contents not enumerated): %d", d.audit.pruned),
		fmt.Sprintf("Traversal errors: %d", d.audit.walkErrors),
	}
	if d.foldersOnly {
		lines = append(lines, fmt.Sprintf("Maximum depth (0 means unlimited): %d", d.folderDepth))
	} else {
		lines = append(lines, "Excluded extensions: "+valueOrDefault(d.excludedExtensions, "none"))
		lines = append(lines,
			fmt.Sprintf("Files encountered: %d = %d included + %d skipped + %d failed", d.audit.discovered, d.files, d.audit.omitted, d.audit.failed),
			"Counts exclude the selected root and contents of unsearched folders.")
	}
	if d.errors > 0 {
		lines = append(lines, "INCOMPLETE: Review the errors in the exclusions log before relying on this inventory.")
	}
	return lines
}

func exclusionDetail(name, reason string) string {
	switch reason {
	case "excluded extension":
		return "The scan settings exclude files ending in " + filepath.Ext(name)
	case "hidden path":
		return "The hidden file filter skips names that start with a dot."
	case "os noise":
		switch {
		case strings.HasSuffix(strings.ToLower(name), ".tmp"):
			return "The temporary file filter skips files ending in .tmp."
		case strings.HasPrefix(name, "~$"), strings.HasPrefix(strings.ToLower(name), ".~lock."):
			return "The name matches a temporary file that office software creates while a document is open."
		case strings.HasPrefix(name, "._"):
			return "The name starts with ._, which Macs use for extra file information. The system file filter skips these names."
		default:
			return "The system file filter skips this name because it is commonly used by the operating system."
		}
	}
	return reason
}
