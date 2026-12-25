package main

import (
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// checkReportDir refuses a folder inside a Git repository, because the reports
// hold names and job numbers, and one that already has a report. dir need not
// exist.
func checkReportDir(dir string, files ...string) error {
	path, err := filepath.Abs(dir)
	if err != nil {
		return errors.New("输出目录不正确")
	}
	existing := path
	for {
		if _, err := os.Stat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return errors.New("输出目录不正确")
		}
		existing = parent
	}
	if existing, err = filepath.EvalSymlinks(existing); err != nil {
		return errors.New("输出目录不正确")
	}
	for folder := existing; ; folder = filepath.Dir(folder) {
		if _, err := os.Lstat(filepath.Join(folder, ".git")); err == nil {
			return errors.New("输出目录在代码仓库里。文件含姓名和工号，请换一个仓库以外的目录")
		}
		if folder == filepath.Dir(folder) {
			break
		}
	}
	for _, file := range files {
		if _, err := os.Lstat(filepath.Join(path, file)); err == nil {
			return errors.New("输出目录里已有 " + file + "，请换一个目录")
		}
	}
	return nil
}

// writeReport creates a CSV file that Excel opens with readable Chinese and
// without running formulas. It never overwrites a file.
func writeReport(dir, name string, header []string, rows [][]string) (err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if _, err := file.WriteString("\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	writer.UseCRLF = true
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, cells := range rows {
		safe := make([]string, len(cells))
		for i, cell := range cells {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				cell = "'" + cell
			}
			safe[i] = cell
		}
		if err := writer.Write(safe); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}
