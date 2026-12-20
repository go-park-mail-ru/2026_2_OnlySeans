package db_test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestMigrationVersionsAreUniqueAcrossServices(t *testing.T) {
	namePattern := regexp.MustCompile(`^(\d+)_.*\.up\.sql$`)
	versions := make(map[int]string)

	for _, pattern := range []string{"migrations/*.up.sql", "../services/*/db/migrations/*.up.sql"} {
		paths, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range paths {
			match := namePattern.FindStringSubmatch(filepath.Base(path))
			if match == nil {
				t.Fatalf("Invalid migration filename: %s", path)
			}

			version, err := strconv.Atoi(match[1])
			if err != nil {
				t.Fatal(err)
			}

			if previous, exists := versions[version]; exists {
				t.Errorf("Migration version %d is shared by %s and %s", version, previous, path)
			}

			versions[version] = path
		}
	}

	if len(versions) == 0 {
		t.Fatal("No migrations found")
	}
}
