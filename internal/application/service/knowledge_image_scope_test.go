package service

import (
	"context"
	"net/http"
	"testing"

	apperrors "github.com/Tencent/WeKnora/internal/errors"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type imageScopeChunkService struct {
	interfaces.ChunkService
	chunk *types.Chunk
}

func (s imageScopeChunkService) GetChunkByID(context.Context, string) (*types.Chunk, error) {
	return s.chunk, nil
}

func (s imageScopeChunkService) ListChunkByParentID(context.Context, uint64, string) ([]*types.Chunk, error) {
	return nil, nil
}

func TestUpdateImageInfoRejectsOtherDocumentAndUnboundImage(t *testing.T) {
	chunk := &types.Chunk{TenantID: 7, KnowledgeID: "doc-a", ImageInfo: `[{"url":"local://7/exports/a.png"}]`}
	svc := &knowledgeService{chunkService: imageScopeChunkService{chunk: chunk}}
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))

	for _, tc := range []struct {
		documentID, imageInfo string
		status                int
	}{
		{"doc-b", chunk.ImageInfo, http.StatusNotFound},
		{"doc-a", `[{"url":"local://7/exports/b.png"}]`, http.StatusBadRequest},
		{"doc-a", `[null]`, http.StatusBadRequest},
	} {
		err := svc.UpdateImageInfo(ctx, tc.documentID, "chunk", tc.imageInfo)
		appErr, ok := apperrors.IsAppError(err)
		require.True(t, ok)
		require.Equal(t, tc.status, appErr.HTTPCode)
		require.Equal(t, `[{"url":"local://7/exports/a.png"}]`, chunk.ImageInfo)
	}
}
