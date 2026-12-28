package processors

import (
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/go/packages"

	"github.com/golangci/golangci-lint/v2/pkg/logutils"
	"github.com/golangci/golangci-lint/v2/pkg/result"
)

func TestInvalidIssue_Process(t *testing.T) {
	logger := logutils.NewStderrLog(logutils.DebugKeyInvalidIssue)
	logger.SetLevel(logutils.LogLevelDebug)

	p := NewInvalidIssue(logger, []*packages.Package{
		{
			GoFiles: []string{"test.go"},
			Module: &packages.Module{
				GoMod: "go.mod",
			},
		},
	})

	testCases := []struct {
		desc     string
		issues   []*result.Issue
		expected []*result.Issue
	}{
		{
			desc: "typecheck",
			issues: []*result.Issue{
				{FromLinter: "typecheck"},
			},
			expected: []*result.Issue{
				{FromLinter: "typecheck"},
			},
		},
		{
			desc: "keep only typecheck issues if any exist",
			issues: []*result.Issue{
				{FromLinter: "typecheck"},
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "test.go",
					},
				},
			},
			expected: []*result.Issue{
				{FromLinter: "typecheck"},
			},
		},
		{
			desc: "typecheck with allowed Go file",
			issues: []*result.Issue{
				{
					FromLinter: "typecheck",
					Pos: token.Position{
						Filename: "test.go",
					},
				},
			},
			expected: []*result.Issue{
				{
					FromLinter: "typecheck",
					Pos: token.Position{
						Filename: "test.go",
					},
				},
			},
		},
		{
			desc: "typecheck with path outside loaded packages",
			issues: []*result.Issue{
				{
					FromLinter: "typecheck",
					Pos: token.Position{
						Filename: filepath.Join("..", "..", "secret.go"),
						Line:     1,
					},
				},
			},
			expected: []*result.Issue{},
		},
		{
			desc: "Go file",
			issues: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "test.go",
					},
				},
			},
			expected: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "test.go",
					},
				},
			},
		},
		{
			desc: "go.mod",
			issues: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "go.mod",
					},
				},
			},
			expected: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "go.mod",
					},
				},
			},
		},
		{
			desc: "non Go file",
			issues: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "test.txt",
					},
				},
			},
			expected: []*result.Issue{},
		},
		{
			desc: "no filename",
			issues: []*result.Issue{
				{
					FromLinter: "example",
					Pos: token.Position{
						Filename: "",
					},
				},
			},
			expected: []*result.Issue{},
		},
	}

	for _, test := range testCases {
		t.Run(test.desc, func(t *testing.T) {
			t.Parallel()

			after, err := p.Process(test.issues)
			require.NoError(t, err)

			assert.Equal(t, test.expected, after)
		})
	}
}

func TestInvalidIssue_Process_symlinkOutsidePackage(t *testing.T) {
	logger := logutils.NewStderrLog(logutils.DebugKeyInvalidIssue)
	logger.SetLevel(logutils.LogLevelDebug)

	packageDir := t.TempDir()
	outsideDir := t.TempDir()

	outsideFile := filepath.Join(outsideDir, "secret.go")
	require.NoError(t, os.WriteFile(outsideFile, []byte("package main\n"), 0o600))

	link := filepath.Join(packageDir, "leak.go")
	require.NoError(t, os.Symlink(outsideFile, link))

	p := NewInvalidIssue(logger, []*packages.Package{
		{
			Dir:     packageDir,
			GoFiles: []string{link},
		},
	})

	after, err := p.Process([]*result.Issue{
		{
			FromLinter: "typecheck",
			Pos: token.Position{
				Filename: link,
				Line:     1,
			},
		},
	})
	require.NoError(t, err)

	assert.Empty(t, after)
}
