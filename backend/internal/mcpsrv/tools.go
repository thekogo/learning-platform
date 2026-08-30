package mcpsrv

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// The tool inputs. Field descriptions travel to the Agent as the tool's JSON
// schema, so they are written for it to read, not for us.

type roadmapRef struct {
	RoadmapID string `json:"roadmap_id" jsonschema:"Id of the Roadmap, from list_roadmaps."`
}

type emptyInput struct{}

type createRoadmapInput struct {
	ClientRequestID string                  `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	Title           string                  `json:"title" jsonschema:"Short name for the goal, for example \"Rust ownership and borrowing\"."`
	Goal            string                  `json:"goal,omitempty" jsonschema:"What the Learner will be able to do once they finish."`
	Milestones      []domain.MilestoneInput `json:"milestones" jsonschema:"Between 3 and 30 Milestones, in the suggested study order. Each must cite at least one Reference."`
}

type updateRoadmapInput struct {
	ClientRequestID string  `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string  `json:"roadmap_id" jsonschema:"Id of the Roadmap to change."`
	Title           *string `json:"title,omitempty" jsonschema:"New title. Omit to leave it as it is."`
	Goal            *string `json:"goal,omitempty" jsonschema:"New goal. Omit to leave it as it is."`
}

type addMilestoneInput struct {
	ClientRequestID string                `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string                `json:"roadmap_id" jsonschema:"Id of the Roadmap to add to."`
	Position        *int                  `json:"position,omitempty" jsonschema:"1-based place to insert at. Omit to append at the end."`
	Milestone       domain.MilestoneInput `json:"milestone" jsonschema:"The Milestone. It must cite at least one Reference."`
}

type updateMilestoneInput struct {
	ClientRequestID  string                  `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID        string                  `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID      string                  `json:"milestone_id" jsonschema:"Id of the Milestone to revise."`
	Title            *string                 `json:"title,omitempty" jsonschema:"New title. Omit to leave it as it is."`
	Body             *string                 `json:"body,omitempty" jsonschema:"New material, Markdown, at most 20 KB. Omit to leave it as it is."`
	References       []domain.ReferenceInput `json:"references,omitempty" jsonschema:"Replaces the whole list of References; must still have at least one entry. Omit to keep the existing ones."`
	ExpectedRevision *int                    `json:"expected_revision,omitempty" jsonschema:"The Milestone's current revision, from get_milestone. If given and it no longer matches, the write is rejected as a conflict instead of silently overwriting a change you have not seen. Omit to overwrite unconditionally."`
}

// milestoneRef names one Milestone, for get_milestone.
type milestoneRef struct {
	RoadmapID   string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID string `json:"milestone_id" jsonschema:"Id of the Milestone to read."`
}

type getMilestonesInput struct {
	RoadmapID    string   `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestones belong to."`
	MilestoneIDs []string `json:"milestone_ids" jsonschema:"Up to 30 Milestone ids to read in one call — the most a Roadmap can ever hold."`
}

// milestoneDetailList is what get_milestones answers with.
type milestoneDetailList struct {
	Milestones []service.AgentMilestoneDetail `json:"milestones"`
}

type appendToMilestoneInput struct {
	ClientRequestID  string `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID        string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID      string `json:"milestone_id" jsonschema:"Id of the Milestone to add to."`
	Content          string `json:"content" jsonschema:"Markdown to insert."`
	Position         string `json:"position" jsonschema:"One of \"end\", \"start\", or \"after_heading\"."`
	AfterHeading     string `json:"after_heading,omitempty" jsonschema:"Required when position is \"after_heading\": the exact heading line to insert after, copied verbatim from get_milestone's body, leading # characters included. No match, or more than one, is rejected rather than guessed."`
	ExpectedRevision *int   `json:"expected_revision,omitempty" jsonschema:"The Milestone's current revision, from get_milestone. If given and it no longer matches, the write is rejected as a conflict instead of silently overwriting a change you have not seen. Omit to overwrite unconditionally."`
}

type patchMilestoneSectionInput struct {
	ClientRequestID  string `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID        string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID      string `json:"milestone_id" jsonschema:"Id of the Milestone to edit."`
	Heading          string `json:"heading" jsonschema:"The exact heading line to act on, copied verbatim from get_milestone's body, leading # characters included. No match, or more than one, is rejected rather than guessed."`
	NewContent       string `json:"new_content,omitempty" jsonschema:"New content for the section. Ignored, and may be omitted, when mode is \"delete\"."`
	Mode             string `json:"mode" jsonschema:"One of \"replace\" (keep the heading, replace what is under it), \"append\" (keep the heading and its content, add this after it), or \"delete\" (remove the heading and its whole section)."`
	ExpectedRevision *int   `json:"expected_revision,omitempty" jsonschema:"The Milestone's current revision, from get_milestone. If given and it no longer matches, the write is rejected as a conflict instead of silently overwriting a change you have not seen. Omit to overwrite unconditionally."`
}

type mergeMilestonesInput struct {
	ClientRequestID    string   `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID          string   `json:"roadmap_id" jsonschema:"Id of the Roadmap every Milestone below belongs to."`
	TargetMilestoneID  string   `json:"target_milestone_id" jsonschema:"Id of the Milestone the others merge into. This is the id that survives."`
	SourceMilestoneIDs []string `json:"source_milestone_ids" jsonschema:"Milestones to merge into target_milestone_id, in the order their content should appear. Must belong to the same Roadmap as target_milestone_id."`
	MergeStrategy      string   `json:"merge_strategy" jsonschema:"\"append\" — target's body, then each source's body in the order given — or \"prepend\" — each source's body in the order given, then target's."`
	QuizStrategy       string   `json:"quiz_strategy" jsonschema:"\"keep_target\" leaves target's Quiz untouched. \"combine\" unions target's questions with every source's, target's first. \"keep_none\" removes target's Quiz entirely."`
	DeleteSources      bool     `json:"delete_sources,omitempty" jsonschema:"True to remove the source Milestones once merged. Their Attempt history survives (never erased); their progress does not — the same trade delete_milestone already makes."`
}

type updateQuizQuestionInput struct {
	ClientRequestID      string                `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID            string                `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID          string                `json:"milestone_id" jsonschema:"Id of the Milestone whose Quiz you are changing."`
	QuestionID           *string               `json:"question_id,omitempty" jsonschema:"Id of an existing question, from get_quiz. Omit to add a new question."`
	Question             *domain.QuestionInput `json:"question,omitempty" jsonschema:"The question's content, to add or to replace question_id's. Omit only when delete is true."`
	Delete               bool                  `json:"delete,omitempty" jsonschema:"True to remove question_id. Requires question_id; question must be omitted. Refused if it would drop the Quiz below 3 questions."`
	ExpectedQuizRevision *int                  `json:"expected_quiz_revision,omitempty" jsonschema:"The Quiz's current revision, from get_quiz — independent of the Milestone's own revision, which get_milestone returns. If given and it no longer matches, the write is rejected as a conflict."`
}

type searchContentInput struct {
	Query     string  `json:"query" jsonschema:"Text to search for in Milestone titles and bodies. Plain substring matching, not ranked."`
	RoadmapID *string `json:"roadmap_id,omitempty" jsonschema:"Limit the search to one Roadmap. Omit to search every Roadmap you can read — owned and pinned, never another Learner's."`
}

// searchHitList is what search_content answers with.
type searchHitList struct {
	Hits []service.SearchHit `json:"hits"`
}

type milestoneHistoryInput struct {
	RoadmapID   string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID string `json:"milestone_id" jsonschema:"Id of the Milestone whose history you want."`
	Limit       int    `json:"limit,omitempty" jsonschema:"How many snapshots to return, newest first. Defaults to, and is capped at, 10 — the ring buffer never holds more."`
}

// milestoneHistoryList is what get_milestone_history answers with.
type milestoneHistoryList struct {
	History []service.MilestoneHistorySnapshot `json:"history"`
}

type restoreMilestoneVersionInput struct {
	ClientRequestID  string `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID        string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID      string `json:"milestone_id" jsonschema:"Id of the Milestone to restore."`
	HistoryID        string `json:"history_id" jsonschema:"Id of the snapshot to restore, from get_milestone_history."`
	ExpectedRevision *int   `json:"expected_revision,omitempty" jsonschema:"The Milestone's current revision, from get_milestone. If given and it no longer matches, the write is rejected as a conflict instead of silently overwriting a change you have not seen."`
}

type deleteMilestoneInput struct {
	ClientRequestID string `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID     string `json:"milestone_id" jsonschema:"Id of the Milestone to remove."`
}

type reorderMilestonesInput struct {
	ClientRequestID string   `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string   `json:"roadmap_id" jsonschema:"Id of the Roadmap to reorder."`
	MilestoneIDs    []string `json:"milestone_ids" jsonschema:"Every Milestone of the Roadmap, once each, in the new suggested order."`
}

type quizInput struct {
	ClientRequestID string           `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string           `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID     string           `json:"milestone_id" jsonschema:"Id of the Milestone the Quiz belongs to."`
	Quiz            domain.QuizInput `json:"quiz" jsonschema:"The Quiz: at least 3 questions with fixed answers."`
}

type publishRoadmapInput struct {
	ClientRequestID string `json:"client_request_id,omitempty" jsonschema:"An id you generate for this write. Retry with the same value after a timeout and the original response is returned instead of writing twice."`
	RoadmapID       string `json:"roadmap_id" jsonschema:"Id of the Roadmap to publish. Must be one you own."`
}

type attemptDetailInput struct {
	RoadmapID   string `json:"roadmap_id" jsonschema:"Id of the Roadmap the Milestone belongs to."`
	MilestoneID string `json:"milestone_id" jsonschema:"Id of the Milestone whose Attempts you want."`
	Limit       int    `json:"limit,omitempty" jsonschema:"How many Attempts to return, newest first. Defaults to 20."`
}

// A roadmapList is what list_roadmaps answers with.
type roadmapList struct {
	Roadmaps []service.RoadmapSummary `json:"roadmaps"`
}

// addTools registers every tool on a server bound to one Learner.
//
// The handlers close over learnerID rather than reading it from the request:
// the credential was resolved once, by internal/identity, before this server
// was built, and there is no second place a tool could get a different answer.
func (s *Server) addTools(srv *mcp.Server, learnerID string) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolListRoadmaps,
		Title:       "List Roadmaps",
		Description: descListRoadmaps,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, roadmapList, error) {
		items, err := s.svc.ListRoadmaps(ctx, learnerID)
		if err != nil {
			return nil, roadmapList{}, s.toolError(ctx, service.ToolListRoadmaps, err)
		}
		if items == nil {
			items = []service.RoadmapSummary{}
		}
		return nil, roadmapList{Roadmaps: items}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolCreateRoadmap,
		Title:       "Create a Roadmap",
		Description: descCreateRoadmap,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createRoadmapInput) (*mcp.CallToolResult, service.RoadmapWritten, error) {
		out, err := s.svc.CreateRoadmap(ctx, learnerID, in.ClientRequestID, domain.RoadmapInput{
			Title: in.Title, Goal: in.Goal, Milestones: in.Milestones,
		})
		return nil, out, s.toolError(ctx, service.ToolCreateRoadmap, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolUpdateRoadmap,
		Title:       "Update a Roadmap",
		Description: descUpdateRoadmap,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateRoadmapInput) (*mcp.CallToolResult, service.RoadmapWritten, error) {
		out, err := s.svc.UpdateRoadmap(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.Title, in.Goal)
		return nil, out, s.toolError(ctx, service.ToolUpdateRoadmap, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolAddMilestone,
		Title:       "Add a Milestone",
		Description: descAddMilestone,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addMilestoneInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.AddMilestone(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.Position, in.Milestone)
		return nil, out, s.toolError(ctx, service.ToolAddMilestone, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolUpdateMilestone,
		Title:       "Update a Milestone",
		Description: descUpdateMilestone,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateMilestoneInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.UpdateMilestone(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID,
			in.Title, in.Body, in.References, in.References != nil, in.ExpectedRevision)
		return nil, out, s.toolError(ctx, service.ToolUpdateMilestone, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetMilestone,
		Title:       "Read a Milestone",
		Description: descGetMilestone,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in milestoneRef) (*mcp.CallToolResult, service.AgentMilestoneDetail, error) {
		out, err := s.svc.GetMilestoneForAgent(ctx, learnerID, in.RoadmapID, in.MilestoneID)
		return nil, out, s.toolError(ctx, service.ToolGetMilestone, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetMilestones,
		Title:       "Read several Milestones",
		Description: descGetMilestones,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getMilestonesInput) (*mcp.CallToolResult, milestoneDetailList, error) {
		items, err := s.svc.GetMilestonesForAgent(ctx, learnerID, in.RoadmapID, in.MilestoneIDs)
		if err != nil {
			return nil, milestoneDetailList{}, s.toolError(ctx, service.ToolGetMilestones, err)
		}
		if items == nil {
			items = []service.AgentMilestoneDetail{}
		}
		return nil, milestoneDetailList{Milestones: items}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolDeleteMilestone,
		Title:       "Delete a Milestone",
		Description: descDeleteMilestone,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deleteMilestoneInput) (*mcp.CallToolResult, service.MilestoneDeleted, error) {
		out, err := s.svc.DeleteMilestone(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID)
		return nil, out, s.toolError(ctx, service.ToolDeleteMilestone, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolReorderMilestones,
		Title:       "Reorder Milestones",
		Description: descReorderMilestones,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in reorderMilestonesInput) (*mcp.CallToolResult, service.MilestonesReordered, error) {
		out, err := s.svc.ReorderMilestones(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneIDs)
		return nil, out, s.toolError(ctx, service.ToolReorderMilestones, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolAppendToMilestone,
		Title:       "Add to a Milestone's body",
		Description: descAppendToMilestone,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in appendToMilestoneInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.AppendToMilestone(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID,
			in.Content, in.Position, in.AfterHeading, in.ExpectedRevision)
		return nil, out, s.toolError(ctx, service.ToolAppendToMilestone, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolPatchMilestoneSection,
		Title:       "Edit one section of a Milestone's body",
		Description: descPatchMilestoneSection,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in patchMilestoneSectionInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.PatchMilestoneSection(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID,
			in.Heading, in.NewContent, in.Mode, in.ExpectedRevision)
		return nil, out, s.toolError(ctx, service.ToolPatchMilestoneSection, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolMergeMilestones,
		Title:       "Merge Milestones",
		Description: descMergeMilestones,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mergeMilestonesInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.MergeMilestones(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.TargetMilestoneID,
			in.SourceMilestoneIDs, in.MergeStrategy, in.QuizStrategy, in.DeleteSources)
		return nil, out, s.toolError(ctx, service.ToolMergeMilestones, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetQuiz,
		Title:       "Read a Quiz",
		Description: descGetQuiz,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in milestoneRef) (*mcp.CallToolResult, service.AgentQuizView, error) {
		out, err := s.svc.GetQuizForAgent(ctx, learnerID, in.RoadmapID, in.MilestoneID)
		return nil, out, s.toolError(ctx, service.ToolGetQuiz, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolAttachQuiz,
		Title:       "Attach a Quiz",
		Description: descAttachQuiz,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in quizInput) (*mcp.CallToolResult, service.QuizWritten, error) {
		out, err := s.svc.AttachQuiz(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID, in.Quiz)
		return nil, out, s.toolError(ctx, service.ToolAttachQuiz, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolUpdateQuiz,
		Title:       "Update a Quiz",
		Description: descUpdateQuiz,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in quizInput) (*mcp.CallToolResult, service.QuizWritten, error) {
		out, err := s.svc.UpdateQuiz(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID, in.Quiz)
		return nil, out, s.toolError(ctx, service.ToolUpdateQuiz, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolUpdateQuizQuestion,
		Title:       "Add, replace, or delete one Quiz question",
		Description: descUpdateQuizQuestion,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateQuizQuestionInput) (*mcp.CallToolResult, service.QuizWritten, error) {
		out, err := s.svc.UpdateQuizQuestion(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID,
			in.QuestionID, in.Question, in.Delete, in.ExpectedQuizRevision)
		return nil, out, s.toolError(ctx, service.ToolUpdateQuizQuestion, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolPublishRoadmap,
		Title:       "Publish a Roadmap",
		Description: descPublishRoadmap,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in publishRoadmapInput) (*mcp.CallToolResult, service.PublishedVersionWritten, error) {
		out, err := s.svc.PublishRoadmap(ctx, learnerID, in.ClientRequestID, in.RoadmapID)
		return nil, out, s.toolError(ctx, service.ToolPublishRoadmap, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetProgress,
		Title:       "Read progress",
		Description: descGetProgress,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in roadmapRef) (*mcp.CallToolResult, service.ProgressReport, error) {
		out, err := s.svc.GetProgress(ctx, learnerID, in.RoadmapID)
		return nil, out, s.toolError(ctx, service.ToolGetProgress, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetAttemptDetail,
		Title:       "Read Attempt answers",
		Description: descGetAttemptDetail,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attemptDetailInput) (*mcp.CallToolResult, service.AttemptDetail, error) {
		out, err := s.svc.GetAttemptDetail(ctx, learnerID, in.RoadmapID, in.MilestoneID, in.Limit)
		return nil, out, s.toolError(ctx, service.ToolGetAttemptDetail, err)
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolSearchContent,
		Title:       "Search Milestone content",
		Description: descSearchContent,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchContentInput) (*mcp.CallToolResult, searchHitList, error) {
		hits, err := s.svc.SearchContent(ctx, learnerID, in.RoadmapID, in.Query)
		if err != nil {
			return nil, searchHitList{}, s.toolError(ctx, service.ToolSearchContent, err)
		}
		if hits == nil {
			hits = []service.SearchHit{}
		}
		return nil, searchHitList{Hits: hits}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolGetMilestoneHistory,
		Title:       "Read a Milestone's history",
		Description: descGetMilestoneHistory,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in milestoneHistoryInput) (*mcp.CallToolResult, milestoneHistoryList, error) {
		history, err := s.svc.GetMilestoneHistory(ctx, learnerID, in.RoadmapID, in.MilestoneID, in.Limit)
		if err != nil {
			return nil, milestoneHistoryList{}, s.toolError(ctx, service.ToolGetMilestoneHistory, err)
		}
		if history == nil {
			history = []service.MilestoneHistorySnapshot{}
		}
		return nil, milestoneHistoryList{History: history}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        service.ToolRestoreMilestoneVersion,
		Title:       "Restore a Milestone to a past version",
		Description: descRestoreMilestoneVersion,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in restoreMilestoneVersionInput) (*mcp.CallToolResult, service.MilestoneWritten, error) {
		out, err := s.svc.RestoreMilestoneVersion(ctx, learnerID, in.ClientRequestID, in.RoadmapID, in.MilestoneID,
			in.HistoryID, in.ExpectedRevision)
		return nil, out, s.toolError(ctx, service.ToolRestoreMilestoneVersion, err)
	})
}

func boolPtr(b bool) *bool { return &b }
