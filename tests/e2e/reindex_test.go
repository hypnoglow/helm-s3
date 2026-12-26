package e2e

import (
	"path/filepath"
	"testing"

	"github.com/minio/minio-go/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"helm.sh/helm/v3/pkg/repo"
)

func TestReindex(t *testing.T) {
	const (
		repoName = "test-reindex"
		repoDir  = "charts"
		chart    = "foo-1.2.3.tgz"
	)

	setupRepo(t, repoName, repoDir)
	defer teardownRepo(t, repoName)

	// Bypass push so the chart exists in storage but not in either index.
	_, err := mc.FPutObject(repoName, repoDir+"/"+chart, "testdata/"+chart, minio.PutObjectOptions{
		ContentType: defaultChartsContentType,
	})
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		flags   string
		wantURL string
	}{
		{"absolute", "", "s3://" + repoName + "/" + repoDir + "/" + chart},
		{"relative", " --relative", chart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, stdout, stderr := command("helm s3 reindex " + repoName + tc.flags)
			require.NoError(t, cmd.Run(), stderr)
			assert.Contains(t, stdout.String(), "successfully reindexed")

			// Verify the uploaded index, including replacement on a second run.
			indexFile := filepath.Join(t.TempDir(), "index.yaml")
			err := mc.FGetObject(repoName, repoDir+"/index.yaml", indexFile, minio.GetObjectOptions{})
			require.NoError(t, err)
			idx, err := repo.LoadIndexFile(indexFile)
			require.NoError(t, err)
			require.Len(t, idx.Entries["foo"], 1)
			entry := idx.Entries["foo"][0]
			assert.Equal(t, "1.2.3", entry.Version)
			assert.Equal(t, []string{tc.wantURL}, entry.URLs)
			assert.NotEmpty(t, entry.Digest)

			// A local search should work without an explicit repo update.
			cmd, stdout, stderr = command(makeSearchCommand(repoName, "foo"))
			require.NoError(t, cmd.Run(), stderr)
			assert.Contains(t, stdout.String(), repoName+"/foo")
		})
	}
}
