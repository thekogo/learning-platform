package mcpsrv

// Tool descriptions.
//
// These matter more than the web UI. The website is read by a Learner who can
// see the form in front of them; these strings are the whole of what an Agent
// knows about the platform before it calls anything. Every content rule the
// server enforces is stated here as well, because a rule an Agent only meets
// as a rejection costs a round trip and sometimes a retry loop.

const serverInstructions = `This is the Learner's study tracker. You author study material into it and
read the Learner's progress back out, so that the next thing you author is
informed by what they actually understood.

The platform stores and marks; it never generates. Everything here was written
by you or by another Agent this Learner runs.

Shape of the data:

  Roadmap    one learning goal, made of Milestones in a suggested order that is
             never enforced. The Learner may study in any order.
  Milestone  one sitting's worth of study. Carries its own material, cites at
             least one Reference, and owns at most one Quiz.
  Reference  an outside source the Milestone points at. Required, always.
  Quiz       questions with fixed answers, so the platform can mark them the
             moment the Learner submits, without you in the loop.
  Attempt    one occasion of the Learner sitting a Quiz. Kept forever.
  Confidence the Learner's own 1-5 rating of a Milestone. Self-reported; never
             infer it and never write it.

Sharing: a Roadmap you author is a Draft until you call publish_roadmap, which
freezes it into a Published Version the Learner can hand to someone else by
link. A Roadmap list_roadmaps shows you that this Learner does not own is one
they reached that way — read it and track progress on it exactly like your
own. The moment you try to *edit* one of those, the platform automatically
creates a Fork — a private copy this Learner now owns — and applies your edit
there instead. The response's roadmap_id changes to the Fork's when this
happens (forked: true); use that id, not the one you sent, from then on.

A normal session: call list_roadmaps to orient, get_progress on whatever the
Learner is working through, get_attempt_detail only where marks or Confidence
are low, and then revise with update_milestone or update_quiz. Author a new
Roadmap with create_roadmap only when the Learner wants a new goal. Call
publish_roadmap once a Roadmap you own is ready for the Learner to share.

Before revising a Milestone you did not just write yourself, call
get_milestone first — it is the only way to read a Milestone's current body
back, and its revision is what update_milestone's optional expected_revision
checks against. Without it you are editing blind, which is how a careful
partial change turns into an accidental full overwrite.

Looking for something specific rather than orienting broadly? search_content
finds it by text across every Roadmap you can read, without a round trip
through list_roadmaps and get_milestone for each candidate. And if a write
ever turns out to be a mistake, get_milestone_history and
restore_milestone_version are the way back — every overwriting edit to a
Milestone is kept a few versions deep, not just the current one.

Two rules worth knowing before your first write:

  * Every Milestone must cite at least one Reference. This is the platform's
    only defence against invented material and it is never relaxed.
  * Every write tool accepts client_request_id. Send a fresh one per distinct
    write and reuse it when retrying, and a timed-out call cannot become two
    Roadmaps.`

const idempotencyNote = `

Idempotency: pass client_request_id, an id you generate for this write. If the
call times out, retry with the same value and you will get the original
response back rather than writing twice. Use a fresh value for every distinct
write.`

const descListRoadmaps = `List this Learner's Roadmaps with a progress summary for each: milestone
count, how many are done, how many are in progress, and when they last touched
it.

This is the orientation call. Start here — you need a roadmap_id before almost
anything else, and the summary tells you which Roadmap is worth reading in
detail. Deleted Roadmaps are not listed and cannot be edited.

Returns titles, ids and counts only. For per-Milestone detail call get_progress.`

const descCreateRoadmap = `Create a whole Roadmap in one atomic call: the Roadmap, all of its Milestones,
each Milestone's References, and any Quizzes. You already hold the whole plan
when you call this, so there is no partial mode — either all of it is stored or
none of it is.

Content rules, all enforced server-side. A submission that breaks one is
rejected whole, with a message naming the offending item:

  * 3 to 30 Milestones. Fewer is not a plan; more should be two Roadmaps.
    This floor applies only here, at creation — once the Roadmap exists,
    delete_milestone may take it down to one.
  * Every Milestone must cite at least one Reference — an absolute http or
    https URL of a source you actually used. This rule exists to keep material
    anchored to something the platform did not invent, and it is never relaxed.
  * A Milestone body is at most 20 KB of Markdown. Longer belongs in a
    Reference or in a second Milestone.
  * A Quiz is optional, but if present it needs at least 3 questions.
  * A multiple_choice question needs at least 3 choices with exactly one
    is_correct. The platform marks without you, so the key must be unambiguous.
  * A short_answer question needs at least one accepted_answers entry. Answers
    are compared trimmed and case-insensitively, so list every spelling you
    would accept.

Milestone order is a suggestion the Learner is free to ignore. Order the list
the way you would teach it anyway.

If a Roadmap with the same title was created by this Learner moments ago, the
call is treated as a retry and the existing Roadmap is returned with
deduplicated: true, rather than creating a second one.` + idempotencyNote

const descUpdateRoadmap = `Change a Roadmap's title or goal. Both are optional; omit one to leave it as it
is. To change Milestones use add_milestone, update_milestone, delete_milestone
or reorder_milestones.

If this Roadmap is one this Learner reached by sharing rather than owns, this
call transparently creates a Fork and edits that instead — the response's
roadmap_id becomes the Fork's, with forked: true, and every later call must use
it, not the id you sent here.` + idempotencyNote

const descAddMilestone = `Add one Milestone to an existing Roadmap. Use this rather than recreating the
Roadmap: the Learner's progress and Attempts are attached to the Milestones
that already exist, and replacing them throws that away.

The new Milestone must cite at least one Reference, and the Roadmap may not
exceed 30 Milestones. Body is at most 20 KB.

Omit position to append. Give position to insert at that 1-based place; the
Milestones after it shift down.

If a Milestone with the same title was added to this Roadmap moments ago, the
call is treated as a retry and the existing Milestone is returned with
deduplicated: true.

If this Roadmap is one this Learner reached by sharing rather than owns, this
call transparently creates a Fork and adds the Milestone there instead — the
response's roadmap_id becomes the Fork's, with forked: true, and every later
call must use it, not the id you sent here.` + idempotencyNote

const descUpdateMilestone = `Revise one Milestone. Every field is optional — send only what changes, so
fixing a title does not cost 20 KB of resent body. To insert or rewrite one
part of a long body without resending the whole thing, prefer
append_to_milestone or patch_milestone_section instead of resending body here.

This is the tool to reach for after reading get_progress and
get_attempt_detail: rewrite the material where the Learner scored badly or
reported low Confidence, and leave the rest alone.

If you send references, they replace the Milestone's whole list of References,
and the new list must still cite at least one — the rule holds on every write,
not only on create. Omit references entirely to keep the existing ones.
Progress, Confidence and Attempts survive an update untouched.

expected_revision is optional. Pass the revision get_milestone (or this same
tool's last response) gave you, and a write that would clobber a change you
have not seen is rejected as a conflict instead of silently applying — the
error tells you to call get_milestone again. Omit it to overwrite
unconditionally, as before. The write itself is never destructive in the way
it might feel: the previous title/body/references are kept in a short history
you can read back and restore with get_milestone_history and
restore_milestone_version.

If this Milestone's Roadmap is one this Learner reached by sharing rather than
owns, this call transparently creates a Fork and edits the copy there instead
— the response's roadmap_id and milestone_id become the Fork's, with
forked: true, and every later call must use them, not the ids you sent here.
A Fork's Milestones start at revision 1 regardless of what you last read, so
an expected_revision held from before the fork will be rejected too — the
error says so explicitly.` + idempotencyNote

const descGetMilestone = `Read one Milestone in full: title, ordinal, body (the whole Markdown, not a
summary), References, its Quiz if it has one — with the answer key, since you
are the one who may need to fix a distractor or a correct-choice flag, not the
Learner reading it on the website — its current revision, and the calling
Learner's own progress and Confidence on it (null if they have never enrolled
in this Roadmap at all yet).

Call this before any partial edit: append_to_milestone, patch_milestone_section
and update_milestone's optional expected_revision all need the revision this
returns, and you cannot safely decide where a heading-addressed edit belongs
without reading the body first. Works the same for a Roadmap you own and one
you are only pinned to via sharing.

This is the fix for the one thing that used to force a full rewrite every
time: without this call an Agent can write a Milestone's body but never read
it back, so every partial fix became a full overwrite. Read first.`

const descGetMilestones = `Read several Milestones of one Roadmap in one call — the same shape
get_milestone answers with, once per id, capped at 30 (the most a Roadmap can
ever hold). Useful before merge_milestones, or when deciding where new
material belongs without a round trip per Milestone.`

const descDeleteMilestone = `Remove one Milestone from a Roadmap. The remaining Milestones are renumbered so
the suggested order stays contiguous.

The Roadmap must keep at least one Milestone. The 3-Milestone minimum applies
only when a Roadmap is created, so a Roadmap born with 3 can still be pruned;
if the Learner is finished with the goal entirely, they delete the Roadmap on
the website rather than you emptying it.

Past Attempts at this Milestone's Quiz are kept — a deleted Milestone does not
erase the record of what the Learner got wrong. The Learner's progress on it
does go, because it described something that no longer exists.

If this Milestone's Roadmap is one this Learner reached by sharing rather than
owns, this call transparently creates a Fork and deletes the copy there
instead — the original this Learner is pinned to is untouched, the response's
roadmap_id becomes the Fork's with forked: true, and every later call must use
it, not the id you sent here.` + idempotencyNote

const descReorderMilestones = `Set a new suggested order for a Roadmap's Milestones, in one transaction.

milestone_ids must list exactly the Milestones of the Roadmap, once each, in
the order you want. A partial list is rejected. The order is a suggestion; the
Learner is never gated on it.

If this Roadmap is one this Learner reached by sharing rather than owns, this
call transparently creates a Fork and reorders the copy there instead — the
response's roadmap_id becomes the Fork's, with forked: true, and every later
call must use it, not the id you sent here.` + idempotencyNote

const descAppendToMilestone = `Insert Markdown into a Milestone's body without resending the whole thing.
position is "end" (append), "start" (prepend), or "after_heading" (insert
right after the section named by after_heading).

after_heading must match a heading line in the current body exactly,
including its leading # characters, for example "## Common pitfalls" — copy
it verbatim from get_milestone. No match, or more than one, is rejected
rather than guessed at: this tool never inserts somewhere you did not ask
for. A section runs to the next heading of any level, or to the end of the
body.

The result is checked against the 20 KB body limit the same way
update_milestone's body is. The pre-write body is kept in a short history —
see get_milestone_history and restore_milestone_version — so this is never a
one-way door.

expected_revision is optional; see update_milestone for what it checks and
what a conflict means.

If this Milestone's Roadmap is one this Learner reached by sharing rather
than owns, this call transparently creates a Fork and edits the copy there
instead — the response's roadmap_id and milestone_id become the Fork's, with
forked: true, and every later call must use them, not the ids you sent
here. A Fork's Milestones start at revision 1, so an expected_revision held
from before the fork will be rejected too.` + idempotencyNote

const descPatchMilestoneSection = `Rewrite one section of a Milestone's body, addressed by its heading, without
resending the rest.

heading must match a line in the current body exactly, including its leading
# characters, for example "## Common pitfalls" — copy it verbatim from
get_milestone. No match, or more than one, is rejected rather than guessed
at. A section runs from its heading to the next heading of any level, or to
the end of the body.

mode: "replace" keeps the heading and swaps out everything under it for
new_content; "append" keeps the heading and its existing content and adds
new_content after it; "delete" removes the heading and its whole section.
new_content is ignored, and may be omitted, when mode is "delete".

The result is checked against the 20 KB body limit the same way
update_milestone's body is, and the pre-write body is kept in a short
history — see get_milestone_history and restore_milestone_version.

expected_revision is optional; see update_milestone for what it checks and
what a conflict means.

If this Milestone's Roadmap is one this Learner reached by sharing rather
than owns, this call transparently creates a Fork and edits the copy there
instead — the response's roadmap_id and milestone_id become the Fork's, with
forked: true, and every later call must use them, not the ids you sent
here. A Fork's Milestones start at revision 1, so an expected_revision held
from before the fork will be rejected too.` + idempotencyNote

const descMergeMilestones = `Combine one or more source Milestones into target_milestone_id, which
survives — use this instead of hand-copying content between Milestones and
deleting the leftovers yourself.

Every source must belong to the same Roadmap as the target, or the whole call
is rejected before anything changes. merge_strategy controls body order:
"append" puts the target's body first, then each source's body in the order
you listed them; "prepend" puts the sources first, in that order, then the
target's body. References from every Milestone involved are combined into
the target's list, deduplicated by URL, so a source's citations are not
silently dropped.

quiz_strategy: "keep_target" leaves the target's Quiz exactly as it is;
"combine" unions the target's questions with every source's that has one,
target's first, into one Quiz on the target; "keep_none" removes the
target's Quiz entirely, rather than leaving an empty one.

delete_sources, if true, removes the source Milestones once the merge lands
— their Attempt history survives (an Attempt is never erased), their
progress does not, the same trade delete_milestone already makes. Remaining
Milestones are renumbered so the suggested order stays contiguous.

This tool has no expected_revision: it can touch several Milestone rows at
once, not one, so there is no single revision to check against. The
pre-merge state of the target is kept in a short history regardless — see
get_milestone_history and restore_milestone_version.

If the Roadmap is one this Learner reached by sharing rather than owns, this
call transparently creates a Fork and merges within the copy there instead —
the response's roadmap_id and milestone_id become the Fork's, with
forked: true, and every later call must use them, not the ids you sent
here.` + idempotencyNote

const descGetQuiz = `Read one Milestone's Quiz in full, including the answer key —
is_correct, accepted_answers, and explanation — unlike the Learner-facing
quiz view, which strips all three before it ever reaches the website. You
are the one who may need to fix a distractor or an ambiguous key, not the
Learner taking the Quiz, so you get to see it.

Also returns the Quiz's own revision — a separate counter from its
Milestone's, so editing one can never conflict with a concurrent edit of the
other. Works the same for a Roadmap you own and one you are only pinned to
via sharing, though a pinned (Published) Quiz has no revision to check and
answers back with revision: null.

Call this before update_quiz_question, the same way get_milestone comes
before append_to_milestone or patch_milestone_section.`

const descAttachQuiz = `Give a Milestone its first Quiz. A Milestone owns at most one, so if it already
has one this fails and you should call update_quiz instead.

The platform marks Quizzes itself, immediately, without an Agent — which is why
every question has a fixed answer:

  * At least 3 questions.
  * multiple_choice: at least 3 choices, exactly one with is_correct true.
  * short_answer: at least one accepted_answers entry. Comparison is trimmed
    and case-insensitive, so "Ownership" matches " ownership ". List every
    spelling and synonym you would mark correct.
  * explanation is optional and is shown to the Learner only after they submit.
    Write it: it is the whole feedback loop for a wrong answer.

Answer keys are never returned to the Learner before marking.

Attaching resets nothing that exists yet — there is no prior Quiz on this
Milestone — but note for later: replacing it wholesale with update_quiz resets
its revision to 1 and gives it a new quiz_id. To change one question later
without that reset, use update_quiz_question.

If this Milestone's Roadmap is one this Learner reached by sharing rather than
owns, this call transparently creates a Fork and attaches the Quiz to the copy
there instead — the response's roadmap_id and milestone_id become the Fork's,
with forked: true, and every later call must use them, not the ids you sent
here.` + idempotencyNote

const descUpdateQuiz = `Replace a Milestone's Quiz wholesale. The Milestone must already have one;
use attach_quiz if it does not.

The old questions are removed, but Attempts already made against them survive
in full: each stored answer keeps a copy of the prompt it was written against,
so the history still reads correctly after a rewrite. Rewriting a Quiz because
the Learner scored badly is expected and costs nothing.

This replaces the Quiz row itself, which resets its revision to 1 and gives it
a new quiz_id — any revision you read from get_quiz before this call no longer
applies afterward. To change, add, or remove one question without that reset,
use update_quiz_question instead.

Same rules as attach_quiz: at least 3 questions; multiple_choice needs at least
3 choices with exactly one correct; short_answer needs at least one accepted
answer, matched trimmed and case-insensitively.

If this Milestone's Roadmap is one this Learner reached by sharing rather than
owns, this call transparently creates a Fork and replaces the Quiz on the copy
there instead — the response's roadmap_id and milestone_id become the Fork's,
with forked: true, and every later call must use them, not the ids you sent
here.` + idempotencyNote

const descUpdateQuizQuestion = `Add, replace, or delete one question of a Milestone's Quiz, instead of
replacing the whole thing with update_quiz.

question_id omitted with question given adds a new question at the end.
question_id given with question given replaces that question's content in
place — same position in the Quiz, new prompt, type, choices or accepted
answers, explanation. question_id given with delete: true removes it;
question must be omitted, and the delete is refused if it would drop the
Quiz below 3 questions — add or replace the one you mean to change instead
of deleting it first.

Each question follows the same rules as attach_quiz: multiple_choice needs
at least 3 choices with exactly one correct; short_answer needs at least one
accepted answer, matched trimmed and case-insensitively.

expected_quiz_revision is optional, and — this is the detail worth reading
twice — it is independent of the Milestone's own revision, which
get_milestone returns. Get expected_quiz_revision from get_quiz, not
get_milestone; the two counters track different things and confusing them is
the mistake this note exists to prevent. If given and it no longer matches,
the write is rejected as a conflict.

If this Milestone's Roadmap is one this Learner reached by sharing rather
than owns, this call transparently creates a Fork and edits the copy there
instead — the response's roadmap_id and milestone_id become the Fork's, with
forked: true. Forking also copies the Quiz fresh with new question ids, so a
question_id named against the original cannot be resolved on the Fork —
call get_quiz again first and use its ids.` + idempotencyNote

const descSearchContent = `Search Milestone titles and bodies for text, across every Roadmap you can
read — owned and pinned, via sharing — or just one if you give roadmap_id.
Useful to check whether something is already covered somewhere before
writing it again in a new Milestone.

Matching is a plain substring search, not ranked by relevance — expect every
hit that contains the text, in Roadmap and Milestone order, not the "best"
ones first. Each hit carries a short snippet around the match, not the whole
body; follow up with get_milestone for the rest. Never searches another
Learner's Roadmaps.`

const descGetMilestoneHistory = `Read a Milestone's past versions, newest first, up to 10 — the most that are
ever kept. Each entry is a full snapshot of title, body and References as
they read just before some write overwrote them, with the id you pass to
restore_milestone_version.

For a Roadmap you are only pinned to via sharing, this always answers with
an empty list, not an error — Published content is a frozen snapshot with no
history of its own to read. An empty list there does not mean the Milestone
was never edited; it means there is nothing this call can show you.`

const descRestoreMilestoneVersion = `Overwrite a Milestone's title, body and References with one of its own past
versions, from get_milestone_history. This is never a one-way door: the
current content is itself snapshotted first, so restoring a restore works
the same way restoring anything else does.

expected_revision is optional; see update_milestone for what it checks and
what a conflict means.

If this Milestone's Roadmap is one this Learner reached by sharing rather
than owns, this call transparently creates a Fork and restores within the
copy there instead — the response's roadmap_id and milestone_id become the
Fork's, with forked: true. A Fork starts with no history of its own, only
the original does, so history_id from before the fork will not resolve —
the error says so.` + idempotencyNote

const descPublishRoadmap = `Freeze a Roadmap you own into a new Published Version — a permanent snapshot
of its current title, goal, Milestones, References and Quizzes — so the
Learner can share it with someone else by link. Owner only: you cannot publish
a Roadmap this Learner reached through sharing rather than authored.

Publishing never changes the Draft, and never removes an earlier Published
Version — anyone already pinned to one keeps reading exactly what they were
pinned to. Call it again after a revision to give new links the update; call
it whenever the Learner has something worth sharing, there is no limit on how
often.` + idempotencyNote

const descGetProgress = `Read the Learner's progress through one Roadmap, Milestone by Milestone:
status, self-reported Confidence, latest mark, best mark, attempt count, and
when they last sat the Quiz.

This is deliberately small and cheap — call it freely. It is what tells you
where to look: a Milestone marked done with Confidence 2, or a best mark of 1
out of 5, is where your next revision belongs.

It does not say which specific answers were wrong. For that, and only where
this call says it is worth it, use get_attempt_detail.`

const descGetAttemptDetail = `Read the per-question answers for one Milestone's Attempts: what the Learner
wrote, and whether it was marked correct.

This is the only way to see which specific answers were wrong, so fetch it for
the Milestones where get_progress showed a low mark or low Confidence — not for
every Milestone in the Roadmap.

Attempts come back newest first. Each answer keeps the prompt as it read at the
time, so an Attempt made before you rewrote the Quiz still makes sense.`
