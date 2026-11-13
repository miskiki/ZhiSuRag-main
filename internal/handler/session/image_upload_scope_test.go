package session

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSaveImageAttachmentsRejectsClientStorageURL(t *testing.T) {
	h := &Handler{}
	err := h.saveImageAttachments(context.Background(), []ImageAttachment{
		{URL: "local://42/exports/other-session.png"},
	}, 42, "")
	require.ErrorContains(t, err, "requires uploaded image data")
}
