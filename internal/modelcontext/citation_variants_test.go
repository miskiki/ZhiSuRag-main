package modelcontext

import (
	"testing"

	"github.com/Tencent/WeKnora/internal/models/chat"
	"github.com/stretchr/testify/require"
)

func TestExpandTextAcceptsBracketReferenceVariants(t *testing.T) {
	registry := newSourceRegistry()
	registry.RegisterChunk(ChunkReference{ChunkID: "chunk-1", DocumentTitle: "Doc"})

	for _, input := range []string{
		`claim <ref id="c1"/>`,
		`claim [ref id="c1"/>]`,
		`claim [ref id="c1"/>`,
		`claim [ref id="c1"]`,
		`claim [ref id='c1']`,
	} {
		require.Equal(t, `claim <kb doc="Doc" chunk_id="chunk-1" />`, registry.ExpandText(input), input)
	}
}

func TestExpandTextDropsUnknownAndMalformedBracketReferences(t *testing.T) {
	registry := newSourceRegistry()
	registry.RegisterChunk(ChunkReference{ChunkID: "chunk-1", DocumentTitle: "Doc"})

	require.Equal(t, "x  y", registry.ExpandText(`x [ref id="c999"/>] y`))
	require.Equal(t, "x  y", registry.ExpandText(`x [ref id="d1"] y`))
	require.Equal(t, "x  y", registry.ExpandText(`x [ref] y`))
	// Ordinary prose that merely starts with "ref" must survive untouched.
	require.Equal(t, "x [reference] y", registry.ExpandText(`x [reference] y`))
}

func TestStreamExpanderHandlesSplitBracketReference(t *testing.T) {
	registry := newSourceRegistry()
	registry.RegisterChunk(ChunkReference{ChunkID: "chunk-1", DocumentTitle: "Doc"})
	expander := newCitationStreamExpander(registry)

	require.Equal(t, "before ", expander.Feed(`before [ref id="c`))
	require.Equal(t, `<kb doc="Doc" chunk_id="chunk-1" /> after`, expander.Feed(`1"/>] after`))
	require.Empty(t, expander.Flush())
}

func TestOutputDropsEmptyMarkdownImages(t *testing.T) {
	registry := newSourceRegistry()
	require.Equal(t, "answer ", registry.ExpandText("answer ![illustration]()"))
	require.Equal(t, "answer ", NewRegistry(true).DecodeOutputText("answer ![illustration]()"))
}

func TestHistoryCompactionNormalizesBracketReferences(t *testing.T) {
	registry := newSourceRegistry()
	messages := []chat.Message{{
		Role:    "assistant",
		Content: `previous [ref id="c1"/>] and [ref id="c2"]`,
	}}

	encoded := registry.EncodeMessagesWithPolicies(messages, nil, nil)
	require.Equal(t, `previous <ref id="c1"/> and <ref id="c2"/>`, encoded[0].Content)
}
