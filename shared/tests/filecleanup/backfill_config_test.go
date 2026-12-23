package filecleanup_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/filecleanup"
)

func TestBackfillRejectsInvalidLocationsBeforeReadingDatabase(t *testing.T) {
	exists := func(context.Context, string) (bool, error) {
		t.Fatal("invalid configuration must not probe storage")
		return false, nil
	}
	valid := filecleanup.Location{Endpoint: "http://storage", Bucket: "catalog", Exists: exists}

	for _, tc := range []struct {
		name      string
		locations []filecleanup.Location
		field     string
	}{
		{name: "no locations", field: "at least one"},
		{name: "missing endpoint", locations: []filecleanup.Location{{Bucket: "catalog", Exists: exists}}, field: "endpoint"},
		{name: "blank endpoint", locations: []filecleanup.Location{{Endpoint: " \t ", Bucket: "catalog", Exists: exists}}, field: "endpoint"},
		{name: "surrounding whitespace", locations: []filecleanup.Location{{Endpoint: " storage ", Bucket: "catalog", Exists: exists}}, field: "endpoint"},
		{name: "non URL endpoint", locations: []filecleanup.Location{{Endpoint: "not-a-url", Bucket: "catalog", Exists: exists}}, field: "absolute HTTP"},
		{name: "unsupported scheme", locations: []filecleanup.Location{{Endpoint: "ftp://storage", Bucket: "catalog", Exists: exists}}, field: "absolute HTTP"},
		{name: "missing host", locations: []filecleanup.Location{{Endpoint: "https:///", Bucket: "catalog", Exists: exists}}, field: "absolute HTTP"},
		{name: "endpoint credentials", locations: []filecleanup.Location{{Endpoint: "https://user:secret@storage", Bucket: "catalog", Exists: exists}}, field: "absolute HTTP"},
		{name: "missing bucket", locations: []filecleanup.Location{{Endpoint: "http://storage", Exists: exists}}, field: "bucket"},
		{name: "invalid second location", locations: []filecleanup.Location{valid, {Bucket: "avatars", Exists: exists}}, field: "location 2: endpoint"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			mock.ExpectClose()

			resolved, unresolved, err := filecleanup.ResolveLegacy(t.Context(), db, tc.locations)
			require.ErrorContains(t, err, tc.field)
			require.Zero(t, resolved)
			require.Zero(t, unresolved)
			require.NoError(t, db.Close())
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}

	require.NoError(t, filecleanup.ValidateLocations([]filecleanup.Location{valid}))
}

func TestBackfillCommandRejectsProbeOnlyConfigBeforeOpeningDatabase(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	require.True(t, ok)

	binary := filepath.Join(t.TempDir(), "media-backfill")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/media-backfill")
	build.Dir = filepath.Join(filepath.Dir(source), "../../..")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "%s", output)

	for _, config := range []string{
		`[{"probe_endpoint":"http://127.0.0.1:1","bucket":"catalog"}]`,
		`[{"endpoint":"http://storage:9000","bucket":"catalog"},{"probe_endpoint":"http://127.0.0.1:1","bucket":"avatars"}]`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		require.NoError(t, os.WriteFile(path, []byte(config), 0600))
		run := exec.CommandContext(t.Context(), binary, "-config", path)

		run.Env = append(os.Environ(), "DATABASE_URL=invalid://database")
		output, err = run.CombinedOutput()
		require.Error(t, err)
		require.Contains(t, string(output), "endpoint is required")
		require.NotContains(t, string(output), "resolved=")
	}
}
