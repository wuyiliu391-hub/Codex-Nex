package cinema

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTimelineAndRender(t *testing.T) {
	dir := t.TempDir()
	svc, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	tl, err := svc.SaveTimeline(Timeline{Name: "demo", Duration: 3, Tracks: []Track{{ID: "v1", Kind: "video"}}})
	if err != nil {
		t.Fatal(err)
	}
	if tl.ID == "" || tl.Name != "demo" {
		t.Fatalf("bad timeline: %+v", tl)
	}
	job, err := svc.EnqueueRender(tl.ID, filepath.Join(dir, "out.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		jobs := svc.ListJobs()
		for _, j := range jobs {
			if j.ID == job.ID && (j.Status == JobCompleted || j.Status == JobFailed) {
				if j.Status != JobCompleted {
					t.Fatalf("job failed: %s", j.Error)
				}
				if _, err := os.Stat(j.OutputPath); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job did not finish")
}
