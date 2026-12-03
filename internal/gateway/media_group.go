package gateway

import (
	"github.com/istoo/owl/internal/catalog"
	"github.com/istoo/owl/internal/media"
)

// retrievalKind is the kind of model an operation of serveRetrieval's is
// asked of.
func retrievalKind(operation string) string {
	switch operation {
	case "rerank":
		return catalog.ServesRerank
	case "speech":
		return catalog.ServesSpeech
	case "transcriptions", "translations":
		return catalog.ServesTranscription
	case "decisions":
		return media.KindDecision
	}
	return catalog.ServesEmbedding
}
