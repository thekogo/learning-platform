package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// respondError writes the one error envelope the whole API speaks.
func respondError(c *gin.Context, err error) {
	e := apierr.From(err)
	if e.Status >= http.StatusInternalServerError {
		slog.ErrorContext(c.Request.Context(), "request failed",
			"path", c.FullPath(), "code", e.Code, "error", e.Unwrap())
	}
	c.JSON(e.Status, e.Response())
}

// pathUUID reads a UUID path parameter, refusing anything that is not one so
// that a malformed id fails as a bad request rather than a database error.
func pathUUID(c *gin.Context, name string) (string, bool) {
	raw := c.Param(name)
	if _, err := uuid.Parse(raw); err != nil {
		respondError(c, apierr.BadRequest("`"+name+"` must be a UUID."))
		return "", false
	}
	return raw, true
}

// pathIDs reads several UUID path parameters at once.
func pathIDs(c *gin.Context, names ...string) ([]string, bool) {
	out := make([]string, 0, len(names))
	for _, name := range names {
		id, ok := pathUUID(c, name)
		if !ok {
			return nil, false
		}
		out = append(out, id)
	}
	return out, true
}

// GET /api/connection-status
func (a *API) connectionStatus(c *gin.Context) {
	status, err := a.svc.AgentConnection(c.Request.Context(), caller(c).Learner.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, status)
}

// GET /api/roadmaps
func (a *API) listRoadmaps(c *gin.Context) {
	items, err := a.svc.ListRoadmaps(c.Request.Context(), caller(c).Learner.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, RoadmapListView{Roadmaps: items})
}

// GET /api/roadmaps/{id}
func (a *API) getRoadmap(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	detail, err := a.svc.GetRoadmap(c.Request.Context(), caller(c).Learner.ID, ids[0])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// DELETE /api/roadmaps/{id}
func (a *API) deleteRoadmap(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	if err := a.svc.DeleteRoadmap(c.Request.Context(), caller(c).Learner.ID, ids[0]); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GET /api/roadmaps/{id}/milestones/{mid}
func (a *API) getMilestone(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}
	detail, err := a.svc.GetMilestone(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// editMilestoneRequest is the body of PUT .../milestones/{mid} — Editor
// Mode's one write. Unlike putProgress, nothing here needs to distinguish an
// absent field from an explicit null, so an ordinary struct bind is enough.
type editMilestoneRequest struct {
	Title            string                  `json:"title"`
	Body             string                  `json:"body"`
	References       []domain.ReferenceInput `json:"references"`
	ExpectedRevision *int                    `json:"expected_revision"`
}

// PUT /api/roadmaps/{id}/milestones/{mid}
//
// Editor Mode: the Learner replaces a Milestone's title, body, and
// references directly, owner only — see ADR-0006. Always a full replace, so
// every field is required, and expected_revision always revision-checks
// (unlike the Agent tools, where it is optional).
func (a *API) putMilestone(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}
	var body editMilestoneRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest(`Send {"title": "...", "body": "...", "references": [{"url": "...", "title": "..."}], "expected_revision": 3}.`))
		return
	}
	if body.ExpectedRevision == nil {
		respondError(c, apierr.BadRequest("`expected_revision` is required."))
		return
	}

	detail, err := a.svc.EditMilestone(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1],
		body.Title, body.Body, body.References, *body.ExpectedRevision)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// PUT /api/roadmaps/{id}/milestones/{mid}/progress
//
// `confidence` is decoded from the raw body rather than a struct so that an
// absent field and an explicit null can be told apart: the first leaves the
// Learner's rating alone, the second clears it.
func (a *API) putProgress(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(c.Request.Body).Decode(&raw); err != nil {
		respondError(c, apierr.BadRequest("Send a JSON body with `status` and/or `confidence`."))
		return
	}

	var status *string
	if v, present := raw["status"]; present {
		if err := json.Unmarshal(v, &status); err != nil || status == nil {
			respondError(c, apierr.BadRequest("`status` must be a string: not_started, in_progress or done."))
			return
		}
	}
	var confidence *int
	_, confidenceGiven := raw["confidence"]
	if confidenceGiven {
		if err := json.Unmarshal(raw["confidence"], &confidence); err != nil {
			respondError(c, apierr.BadRequest("`confidence` must be a whole number from 1 to 5, or null."))
			return
		}
	}

	out, err := a.svc.SetMilestoneProgress(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1], status, confidence, confidenceGiven)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// GET /api/roadmaps/{id}/milestones/{mid}/quiz
func (a *API) getQuiz(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}
	view, err := a.svc.GetQuiz(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type attemptSubmission struct {
	Answers []domain.SubmittedAnswer `json:"answers"`
}

// POST /api/roadmaps/{id}/milestones/{mid}/quiz/attempts
func (a *API) postAttempt(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}
	var body attemptSubmission
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest(`Send {"answers": [{"question_id": "...", "choice_id": "..."} | {"question_id": "...", "text": "..."}]}.`))
		return
	}

	marked, err := a.svc.SubmitAttempt(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1], body.Answers)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, marked)
}

// GET /api/roadmaps/{id}/milestones/{mid}/attempts
func (a *API) listAttempts(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid")
	if !ok {
		return
	}
	limit := 0
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			respondError(c, apierr.BadRequest("`limit` must be a positive whole number."))
			return
		}
		limit = n
	}

	attempts, err := a.svc.ListAttempts(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1], limit)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, AttemptListView{Attempts: attempts})
}

// GET /api/roadmaps/{id}/milestones/{mid}/attempts/{aid}
//
// Without this a Learner could only ever review the Attempt they had just
// submitted; every earlier one would be a pair of numbers.
func (a *API) getAttempt(c *gin.Context) {
	ids, ok := pathIDs(c, "id", "mid", "aid")
	if !ok {
		return
	}
	attempt, err := a.svc.GetAttempt(c.Request.Context(), caller(c).Learner.ID, ids[0], ids[1], ids[2])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, attempt)
}

// POST /api/roadmaps/{id}/enrollment/reset
func (a *API) resetEnrollment(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	out, err := a.svc.ResetEnrollment(c.Request.Context(), caller(c).Learner.ID, ids[0])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// POST /api/roadmaps/{id}/publish
//
// The MCP tool of the same name answers with service.PublishedVersionWritten,
// which carries idempotency and count fields an Agent cares about; the wire
// contract for this route is the plainer `PublishedVersion` shape, so the
// handler narrows it rather than serving the tool's response verbatim.
func (a *API) publishRoadmap(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	written, err := a.svc.PublishRoadmap(c.Request.Context(), caller(c).Learner.ID, "", ids[0])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, service.PublishedVersionView{
		ID: written.PublishedVersionID, RoadmapID: written.RoadmapID,
		Title: written.Title, Goal: written.Goal, PublishedAt: written.PublishedAt,
	})
}

// GET /api/roadmaps/{id}/shared
func (a *API) getSharedRoadmap(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	detail, err := a.svc.GetSharedRoadmap(c.Request.Context(), caller(c).Learner.ID, ids[0])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, detail)
}

// POST /api/roadmaps/{id}/enroll
func (a *API) enrollInShared(c *gin.Context) {
	ids, ok := pathIDs(c, "id")
	if !ok {
		return
	}
	out, err := a.svc.EnrollInShared(c.Request.Context(), caller(c).Learner.ID, ids[0])
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
