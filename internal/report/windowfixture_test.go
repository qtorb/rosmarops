package report_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWriteWindowReviewFixture writes the sample review (its graph and its
// report) to the folder in ROSMAROPS_WINDOW_FIXTURE_DIR, for the findings
// window's tests on Windows, which draw the map of a real review. It only
// runs when that variable is set.
func TestWriteWindowReviewFixture(t *testing.T) {
	out := os.Getenv("ROSMAROPS_WINDOW_FIXTURE_DIR")
	if out == "" {
		t.Skip("set ROSMAROPS_WINDOW_FIXTURE_DIR to write the findings window's sample review")
	}
	dir, _ := savedReview(t)
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
