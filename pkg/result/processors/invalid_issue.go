package processors

import (
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/packages"

	"github.com/golangci/golangci-lint/v2/pkg/logutils"
	"github.com/golangci/golangci-lint/v2/pkg/result"
)

var _ Processor = (*InvalidIssue)(nil)

// InvalidIssue filters invalid reports.
//   - non-go files (except `go.mod`)
//   - reports without file path
//   - files outside the loaded packages
type InvalidIssue struct {
	log logutils.Log

	// allowedFiles contains cleaned absolute paths of the loaded package files.
	allowedFiles map[string]struct{}
}

func NewInvalidIssue(log logutils.Log, pkgs []*packages.Package) *InvalidIssue {
	allowedFiles := make(map[string]struct{})

	packages.Visit(pkgs, func(pkg *packages.Package) bool {
		files := slices.Concat(pkg.GoFiles, pkg.CompiledGoFiles, pkg.OtherFiles)
		for mod := pkg.Module; mod != nil; mod = mod.Replace {
			files = append(files, mod.GoMod)
		}
		for _, file := range files {
			if file != "" {
				allowedFiles[normalizeIssuePath(file)] = struct{}{}
			}
		}

		return true
	}, nil)

	return &InvalidIssue{
		log:          log,
		allowedFiles: allowedFiles,
	}
}

func (InvalidIssue) Name() string {
	return "invalid_issue"
}

func (p InvalidIssue) Process(issues []*result.Issue) ([]*result.Issue, error) {
	tcIssues := filterIssuesUnsafe(issues, func(issue *result.Issue) bool {
		return issue.FromLinter == typeCheckName
	})

	if len(tcIssues) > 0 {
		retIssues := make([]*result.Issue, 0, len(tcIssues))
		for _, issue := range tcIssues {
			keep, err := p.shouldPassIssue(issue)
			if err != nil {
				return nil, err
			}
			if keep {
				retIssues = append(retIssues, issue)
			}
		}

		return retIssues, nil
	}

	return filterIssuesErr(issues, p.shouldPassIssue)
}

func (InvalidIssue) Finish() {}

func (p InvalidIssue) shouldPassIssue(issue *result.Issue) (bool, error) {
	if issue.FilePath() == "" {
		if issue.FromLinter == typeCheckName {
			return true, nil
		}

		p.log.Warnf("no file path for the issue: probably a bug inside the linter %q: %#v", issue.FromLinter, issue)
		return false, nil
	}

	if !p.isAllowedFile(issue.FilePath()) {
		p.log.Infof("issue related to file %s is skipped", issue.FilePath())
		return false, nil
	}

	if issue.FromLinter == typeCheckName {
		return true, nil
	}

	if filepath.Base(issue.FilePath()) == "go.mod" {
		return true, nil
	}

	if !isGoFile(issue.FilePath()) {
		p.log.Infof("issue related to file %s is skipped", issue.FilePath())
		return false, nil
	}

	return true, nil
}

func (p InvalidIssue) isAllowedFile(filePath string) bool {
	normalized := normalizeIssuePath(filePath)
	if _, ok := p.allowedFiles[normalized]; !ok {
		return false
	}

	// Reject symlinks: they can point outside the loaded package files.
	info, err := os.Lstat(normalized)
	return err != nil || info.Mode()&os.ModeSymlink == 0
}

func isGoFile(name string) bool {
	return filepath.Ext(name) == ".go"
}

func normalizeIssuePath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}

	return filepath.Clean(abs)
}
