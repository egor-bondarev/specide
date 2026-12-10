package gitservice

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseStatus(t *testing.T) {
	const hashes = "100644 100644 100644 0123 0123"
	out := strings.Join([]string{
		"# branch.oid 0123",
		"# branch.head feature/limits",
		"# branch.upstream origin/feature/limits",
		"# branch.ab +1 -2",
		"1 .M N... " + hashes + " specs/with space.md",
		"1 D. N... " + hashes + " old.md",
		"1 A. N... " + hashes + " staged.md",
		"2 R. N... " + hashes + " R100 renamed.md",
		"original.md",
		"? new.md",
		"",
	}, "\x00")

	st, err := parseStatus([]byte(out))

	require.NoError(t, err)
	require.Equal(t, Status{
		Branch:   "feature/limits",
		Upstream: "origin/feature/limits",
		Ahead:    1,
		Behind:   2,
		Files: []ChangedFile{
			{Path: "specs/with space.md", State: StateModified},
			{Path: "old.md", State: StateDeleted},
			{Path: "staged.md", State: StateAdded},
			{Path: "renamed.md", State: StateAdded},
			{Path: "new.md", State: StateAdded},
		},
	}, st)
}

func TestParseStatus_RejectsUnknownRecord(t *testing.T) {
	_, err := parseStatus([]byte("u UU N... conflict.md\x00"))

	require.ErrorContains(t, err, "unexpected record")
}
