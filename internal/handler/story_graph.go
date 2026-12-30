package handler

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/Wrath-y/local-rag/internal/graphsnapshot"
	"github.com/Wrath-y/local-rag/internal/storygraph"
	"github.com/gin-gonic/gin"
)

func decodeStoryRequest(c *gin.Context, limit int, target any) bool {
	ns := c.Param("namespace")
	if len(ns) > 255 || strings.TrimSpace(ns) == "" || ns == "." || ns == ".." || strings.ContainsAny(ns, "/\\\x00\r\n") {
		writeGraphError(c, graphsnapshot.NewError(graphsnapshot.CodeInvalidGraphQuery, map[string]any{"field": "namespace"}, nil))
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, int64(limit)))
	raw = bytes.TrimSpace(raw)
	if err != nil || len(raw) == 0 || raw[0] != '{' || graphsnapshot.DecodeStrictJSON(raw, target) != nil {
		// Never reflect private story text in a parse error.
		writeGraphError(c, graphsnapshot.NewError(graphsnapshot.CodeInvalidGraphQuery, map[string]any{"field": "body"}, nil))
		return false
	}
	return true
}

// DraftContext never writes a snapshot, invokes a provider or shares state
// between requests. Only the caller's ordered draft versions participate.
func (h *Handler) DraftContext(c *gin.Context) {
	if !h.namespaceAccessAllowed(c) {
		return
	}
	var request storygraph.DraftRequest
	if !decodeStoryRequest(c, storygraph.MaxBatchBytes, &request) {
		return
	}
	result, err := storygraph.Draft(c.Request.Context(), c.Param("namespace"), request)
	if err != nil {
		writeGraphError(c, graphsnapshot.NewError(graphsnapshot.CodeInvalidGraphQuery, map[string]any{"field": "draft"}, err))
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) StoryPolicy(c *gin.Context) {
	if !h.namespaceAccessAllowed(c) {
		return
	}
	var req storygraph.PolicyRequest
	if !decodeStoryRequest(c, defaultGraphQueryMaxPayloadBytes, &req) {
		return
	}
	policy, err := req.Check()
	if err != nil {
		writeGraphError(c, graphsnapshot.NewError(graphsnapshot.CodeInvalidGraphQuery, map[string]any{"field": "story_policy"}, err))
		return
	}
	c.JSON(http.StatusOK, policy)
}
