package cinema

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
	JobCancelled JobStatus = "cancelled"
)

type Timeline struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Duration  float64        `json:"duration"`
	Tracks    []Track        `json:"tracks"`
	Assets    []Asset        `json:"assets"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	CreatedAt int64          `json:"createdAt"`
	UpdatedAt int64          `json:"updatedAt"`
}

type Track struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // video|audio|subtitle
	Clips []Clip `json:"clips"`
}

type Clip struct {
	ID      string  `json:"id"`
	AssetID string  `json:"assetId"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Offset  float64 `json:"offset"`
	Label   string  `json:"label,omitempty"`
}

type Asset struct {
	ID       string  `json:"id"`
	Path     string  `json:"path"`
	Kind     string  `json:"kind"` // video|audio|image
	Name     string  `json:"name"`
	Duration float64 `json:"duration,omitempty"`
}

type RenderJob struct {
	ID          string    `json:"id"`
	TimelineID  string    `json:"timelineId"`
	Status      JobStatus `json:"status"`
	OutputPath  string    `json:"outputPath,omitempty"`
	Error       string    `json:"error,omitempty"`
	Progress    float64   `json:"progress"`
	CreatedAt   int64     `json:"createdAt"`
	UpdatedAt   int64     `json:"updatedAt"`
	StartedAt   int64     `json:"startedAt,omitempty"`
	CompletedAt int64     `json:"completedAt,omitempty"`
}

type Service struct {
	mu        sync.Mutex
	dir       string
	timelines []Timeline
	jobs      []RenderJob
}

type stateFile struct {
	Timelines []Timeline  `json:"timelines"`
	Jobs      []RenderJob `json:"jobs"`
}

func Open(dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Service{dir: dir}
	_ = s.load()
	return s, nil
}

func (s *Service) path() string {
	return filepath.Join(s.dir, "cinema.json")
}

func (s *Service) load() error {
	b, err := os.ReadFile(s.path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var st stateFile
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	s.timelines = st.Timelines
	s.jobs = st.Jobs
	return nil
}

func (s *Service) saveLocked() error {
	b, err := json.MarshalIndent(stateFile{Timelines: s.timelines, Jobs: s.jobs}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path())
}

func (s *Service) ListTimelines() []Timeline {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Timeline, len(s.timelines))
	copy(out, s.timelines)
	return out
}

func (s *Service) SaveTimeline(t Timeline) (Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	if t.ID == "" {
		t.ID = uuid.NewString()
		t.CreatedAt = now
	}
	if t.Name == "" {
		t.Name = "Untitled"
	}
	t.UpdatedAt = now
	found := false
	for i := range s.timelines {
		if s.timelines[i].ID == t.ID {
			if t.CreatedAt == 0 {
				t.CreatedAt = s.timelines[i].CreatedAt
			}
			s.timelines[i] = t
			found = true
			break
		}
	}
	if !found {
		s.timelines = append(s.timelines, t)
	}
	return t, s.saveLocked()
}

func (s *Service) DeleteTimeline(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.timelines[:0]
	for _, t := range s.timelines {
		if t.ID != id {
			out = append(out, t)
		}
	}
	s.timelines = out
	return s.saveLocked()
}

func (s *Service) GetTimeline(id string) (Timeline, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.timelines {
		if t.ID == id {
			return t, nil
		}
	}
	return Timeline{}, fmt.Errorf("timeline not found")
}

func (s *Service) ListJobs() []RenderJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RenderJob, len(s.jobs))
	copy(out, s.jobs)
	return out
}

func (s *Service) EnqueueRender(timelineID, outputPath string) (RenderJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, t := range s.timelines {
		if t.ID == timelineID {
			found = true
			break
		}
	}
	if !found {
		return RenderJob{}, fmt.Errorf("timeline not found")
	}
	now := time.Now().UnixMilli()
	if outputPath == "" {
		outputPath = filepath.Join(s.dir, "renders", timelineID+"-"+uuid.NewString()[:8]+".mp4")
	}
	_ = os.MkdirAll(filepath.Dir(outputPath), 0o755)
	job := RenderJob{
		ID: uuid.NewString(), TimelineID: timelineID, Status: JobQueued,
		OutputPath: outputPath, CreatedAt: now, UpdatedAt: now,
	}
	s.jobs = append(s.jobs, job)
	if err := s.saveLocked(); err != nil {
		return job, err
	}
	go s.runJob(job.ID)
	return job, nil
}

func (s *Service) runJob(id string) {
	s.mu.Lock()
	var job *RenderJob
	for i := range s.jobs {
		if s.jobs[i].ID == id {
			job = &s.jobs[i]
			break
		}
	}
	if job == nil {
		s.mu.Unlock()
		return
	}
	now := time.Now().UnixMilli()
	job.Status = JobRunning
	job.StartedAt = now
	job.UpdatedAt = now
	job.Progress = 0.1
	_ = s.saveLocked()
	timelineID := job.TimelineID
	output := job.OutputPath
	s.mu.Unlock()

	// ponytail: full ffmpeg graph render; upgrade when cinema UI ships graph export
	err := s.renderStub(timelineID, output)

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].ID != id {
			continue
		}
		s.jobs[i].UpdatedAt = time.Now().UnixMilli()
		s.jobs[i].CompletedAt = s.jobs[i].UpdatedAt
		if err != nil {
			s.jobs[i].Status = JobFailed
			s.jobs[i].Error = err.Error()
			s.jobs[i].Progress = 1
		} else {
			s.jobs[i].Status = JobCompleted
			s.jobs[i].Progress = 1
		}
		_ = s.saveLocked()
		return
	}
}

func (s *Service) renderStub(timelineID, output string) error {
	tl, err := s.GetTimeline(timelineID)
	if err != nil {
		return err
	}
	// Write a render receipt so the job has a real artifact without requiring ffmpeg.
	receipt := map[string]any{
		"timelineId": timelineID,
		"name":       tl.Name,
		"tracks":     len(tl.Tracks),
		"assets":     len(tl.Assets),
		"duration":   tl.Duration,
		"renderedAt": time.Now().UnixMilli(),
		"note":       "stub render; replace with ffmpeg graph when available",
	}
	b, _ := json.MarshalIndent(receipt, "", "  ")
	metaPath := output + ".json"
	if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(metaPath, b, 0o644); err != nil {
		return err
	}
	// touch output path as placeholder
	return os.WriteFile(output, []byte("cinema-render-placeholder\n"), 0o644)
}

func (s *Service) CancelJob(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.jobs {
		if s.jobs[i].ID != id {
			continue
		}
		if s.jobs[i].Status == JobCompleted || s.jobs[i].Status == JobFailed {
			return fmt.Errorf("job already finished")
		}
		s.jobs[i].Status = JobCancelled
		s.jobs[i].UpdatedAt = time.Now().UnixMilli()
		return s.saveLocked()
	}
	return fmt.Errorf("job not found")
}
