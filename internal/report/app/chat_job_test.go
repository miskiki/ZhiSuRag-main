package app

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestChatReportOwnerAndResumeAfterServiceRestart(t *testing.T) {
	dir := t.TempDir()
	id := uuid.NewString()
	owner := context.WithValue(context.Background(), types.UserIDContextKey, "owner")
	other := context.WithValue(context.Background(), types.UserIDContextKey, "other")
	job := Job{
		ID: id, TenantID: 7, OwnerUserID: "owner", Status: StatusRunning,
		KnowledgeIDs: []string{"authorized-file"}, Request: sampleRequest(),
	}
	disk := &Service{cfg: Config{WorkDir: dir}}
	require.NoError(t, disk.persist(&job))
	path := disk.jobDir(job.TenantID, job.ID)
	blocks := []doc.Block{{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: "已经写好的章节"}}}}
	require.NoError(t, saveSection(path, "overview", "facts-v1", blocks))

	r := &fakeRunner{}
	r.run = func(_ context.Context, _ Job, dir string, _ func(string, int, int)) (Stats, []Artifact, error) {
		if !reflect.DeepEqual(blocks, loadSection(dir, "overview", "facts-v1")) || loadSection(dir, "overview", "facts-v2") != nil {
			return Stats{}, nil, fmt.Errorf("wrong chapter checkpoint")
		}
		return Stats{Sections: 1}, nil, nil
	}
	s := newTestService(t, Config{WorkDir: dir}, r)
	_, err := s.Get(other, 7, id)
	require.ErrorIs(t, err, ErrNotFound)
	view, err := s.Get(owner, 7, id)
	require.NoError(t, err)
	require.Equal(t, StatusPaused, view.Status)
	require.Zero(t, r.count())

	_, err = s.Retry(owner, 7, id)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		view, err := s.Get(owner, 7, id)
		return err == nil && view.Status == StatusSucceeded
	}, time.Second, 5*time.Millisecond)
	require.Equal(t, 1, r.count())
}
