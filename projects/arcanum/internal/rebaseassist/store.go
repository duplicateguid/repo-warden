package rebaseassist

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
	"udit.ca/arcanum/internal/git"
	"udit.ca/arcanum/internal/safepath"
)

const (
	fileExt  = ".json"
	filePerm = 0o600
	dirPerm  = 0o700
)

// savedJob is what a restart needs to roll a job back.
type savedJob struct {
	RepoID    string          `json:"repoId"`
	StartedAt time.Time       `json:"startedAt"`
	Kept      *git.KeptRebase `json:"kept"`
}

// store keeps one file for each job that is not settled.
type store struct {
	dir  string
	logf func(format string, args ...any)
}

func (s store) path(repoID string) (string, error) {
	return safepath.Join(s.dir, "", repoID, fileExt)
}

func (s store) save(job savedJob) error {
	path, err := s.path(job.RepoID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, dirPerm); err != nil {
		return err
	}
	data, err := json.Marshal(job)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data, filePerm)
}

// delete removes a saved job, if there is one. A failure is logged: the job is
// then handed to Settle once more at the next start.
func (s store) delete(repoID string) {
	path, err := s.path(repoID)
	if err == nil {
		err = os.Remove(path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.logf("deleting the job of %s: %v", repoID, err)
	}
}

// load returns the saved jobs. A file that cannot be parsed is set aside, so
// that no job writes over it.
func (s store) load() []savedJob {
	files, err := os.ReadDir(s.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.logf("reading the saved jobs: %v", err)
		}
		return nil
	}
	var jobs []savedJob
	for _, file := range files {
		repoID, ok := strings.CutSuffix(file.Name(), fileExt)
		if !ok || file.IsDir() {
			continue
		}
		if job, ok := s.read(repoID, filepath.Join(s.dir, file.Name())); ok {
			jobs = append(jobs, job)
		}
	}
	return jobs
}

func (s store) read(repoID, path string) (savedJob, bool) {
	var job savedJob
	data, err := os.ReadFile(path) //nolint:gosec // a file of our own directory
	if err != nil {
		s.logf("reading the job of %s: %v", repoID, err)
		return job, false
	}
	err = json.Unmarshal(data, &job)
	if err == nil && job.RepoID == repoID && job.Kept != nil && job.Kept.RepoPath != "" {
		return job, true
	}
	aside, asideErr := atomicfile.SetAside(path, time.Now(), filePerm)
	s.logf("the job of %s cannot be read, so its rebase has to be dealt with by hand; moved to %s: %v",
		repoID, aside, errors.Join(err, asideErr))
	return savedJob{}, false
}
