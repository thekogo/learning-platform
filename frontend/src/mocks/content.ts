/**
 * Fixture content for the mock layer — material an Agent would have authored.
 *
 * This is the only place in the repository that holds answer keys. It is read
 * exclusively by the mock request handlers, which strip `is_correct`,
 * `accepted_answers` and `explanation` before answering `GET .../quiz`, exactly
 * as the real backend must.
 */

import type { QuestionType, Reference, Uuid } from "@/lib/api/types";

export interface MockChoice {
  id: Uuid;
  ordinal: number;
  body: string;
  is_correct: boolean;
}

export interface MockQuestion {
  id: Uuid;
  ordinal: number;
  question_type: QuestionType;
  prompt: string;
  explanation: string;
  choices?: MockChoice[];
  accepted_answers?: string[];
}

export interface MockQuiz {
  quiz_id: Uuid;
  questions: MockQuestion[];
}

export interface MockMilestone {
  id: Uuid;
  ordinal: number;
  title: string;
  body: string;
  references: Reference[];
  quiz: MockQuiz | null;
}

export interface MockRoadmap {
  id: Uuid;
  title: string;
  goal: string;
  created_at: string;
  updated_at: string;
  milestones: MockMilestone[];
}

const ref = (id: string, ordinal: number, url: string, title: string): Reference => ({
  id,
  ordinal,
  url,
  title,
});

/* ------------------------------------------------------------ roadmap one */

const indexingMilestones: MockMilestone[] = [
  {
    id: "9a1f0e10-0001-4a00-8000-000000000001",
    ordinal: 1,
    title: "What an index actually is",
    body: `An index is a **separate data structure** that stores a copy of some of your
columns, kept in an order the table itself does not have. Postgres maintains it on every
write so that reads can stop scanning.

That sentence contains the whole trade, and it is worth sitting with before any syntax:

- Reads get faster because the planner can jump instead of scan.
- Writes get slower because every \`INSERT\`, \`UPDATE\` and \`DELETE\` has to maintain
  the index too.
- Disk usage goes up, sometimes by more than the table itself.

## The default: a B-tree

When you write \`CREATE INDEX\` with no other words, you get a B-tree. It is balanced,
it is ordered, and that order is what makes it useful for far more than equality:

\`\`\`sql
create index enrollments_learner_idx on enrollments (learner_id);
\`\`\`

A B-tree on \`learner_id\` can serve all of these:

| Query shape | Served? |
| --- | --- |
| \`where learner_id = $1\` | yes |
| \`where learner_id > $1\` | yes |
| \`order by learner_id\` | yes, no sort step |
| \`where lower(title) = $1\` | **no** — the expression is not what was indexed |

That last row is the one that catches people. An index is on an *expression*, and
\`learner_id\` and \`lower(learner_id)\` are different expressions. If you query through a
function, index through the same function.

## Reading a plan

\`EXPLAIN ANALYZE\` is the only honest answer to "is my index being used?". Guessing is
not a technique.

\`\`\`
Index Scan using enrollments_learner_idx on enrollments  (cost=0.29..8.31 rows=1 width=64)
  Index Cond: (learner_id = '...'::uuid)
\`\`\`

> A \`Seq Scan\` on a small table is not a bug. Postgres will refuse an index when it
> believes scanning is cheaper, and on a thousand rows it is usually right.

## What to take away

Indexes are not free speed. They are a purchase: you pay in write throughput and disk to
buy read latency on a query shape you have actually measured.`,
    references: [
      ref(
        "r-0001",
        1,
        "https://www.postgresql.org/docs/current/indexes-intro.html",
        "PostgreSQL Documentation — Indexes: Introduction",
      ),
      ref(
        "r-0002",
        2,
        "https://use-the-index-luke.com/sql/anatomy",
        "Use The Index, Luke! — Anatomy of an SQL Index",
      ),
    ],
    quiz: {
      quiz_id: "q-0001",
      questions: [
        {
          id: "qq-0001-1",
          ordinal: 1,
          question_type: "multiple_choice",
          prompt: "What does Postgres give you when you write CREATE INDEX with no index type?",
          explanation:
            "B-tree is the default access method. GIN, GiST, BRIN and hash all have to be asked for by name with USING.",
          choices: [
            { id: "qc-1-a", ordinal: 1, body: "A hash index", is_correct: false },
            { id: "qc-1-b", ordinal: 2, body: "A B-tree index", is_correct: true },
            { id: "qc-1-c", ordinal: 3, body: "A GIN index", is_correct: false },
            { id: "qc-1-d", ordinal: 4, body: "A BRIN index", is_correct: false },
          ],
        },
        {
          id: "qq-0001-2",
          ordinal: 2,
          question_type: "multiple_choice",
          prompt:
            "You have an index on `title`. Which query can it serve without an extra sort or filter step?",
          explanation:
            "An index is built over an expression. `lower(title)` and `title` are different expressions, so a plain index on `title` cannot answer a query written through `lower()`.",
          choices: [
            { id: "qc-2-a", ordinal: 1, body: "where lower(title) = 'go'", is_correct: false },
            { id: "qc-2-b", ordinal: 2, body: "where title like '%go%'", is_correct: false },
            { id: "qc-2-c", ordinal: 3, body: "order by title", is_correct: true },
            { id: "qc-2-d", ordinal: 4, body: "where length(title) = 2", is_correct: false },
          ],
        },
        {
          id: "qq-0001-3",
          ordinal: 3,
          question_type: "short_answer",
          prompt:
            "Which SQL command shows you the plan Postgres chose, together with its real timings?",
          explanation:
            "EXPLAIN ANALYZE runs the query and reports actual row counts and timings next to the estimates. Plain EXPLAIN only shows the estimate.",
          accepted_answers: ["explain analyze", "explain analyse", "EXPLAIN ANALYZE"],
        },
        {
          id: "qq-0001-4",
          ordinal: 4,
          question_type: "multiple_choice",
          prompt: "What is the cost of adding an index that nothing queries?",
          explanation:
            "It is maintained on every write and occupies disk, while returning nothing. Unused indexes are a common and invisible tax.",
          choices: [
            { id: "qc-4-a", ordinal: 1, body: "Nothing — unused indexes are inert", is_correct: false },
            {
              id: "qc-4-b",
              ordinal: 2,
              body: "Slower writes and wasted disk, for no read benefit",
              is_correct: true,
            },
            { id: "qc-4-c", ordinal: 3, body: "Slower reads on every other index", is_correct: false },
            { id: "qc-4-d", ordinal: 4, body: "It blocks autovacuum permanently", is_correct: false },
          ],
        },
      ],
    },
  },
  {
    id: "9a1f0e10-0001-4a00-8000-000000000002",
    ordinal: 2,
    title: "Composite indexes and column order",
    body: `A composite index covers several columns at once, and **the order of those columns
decides which queries it can serve**. This is the single highest-leverage thing to
understand about indexing, and it is almost never explained clearly.

\`\`\`sql
create index quiz_attempts_idx
  on quiz_attempts (enrollment_id, milestone_id, submitted_at desc);
\`\`\`

## The leftmost-prefix rule

A composite index is sorted by the first column, then within ties by the second, and so
on — like a phone book sorted by surname, then first name. You can look someone up by
surname alone. You cannot look them up by first name alone.

So the index above serves:

1. \`where enrollment_id = $1\`
2. \`where enrollment_id = $1 and milestone_id = $2\`
3. \`where enrollment_id = $1 and milestone_id = $2 order by submitted_at desc\`

and does **not** usefully serve \`where milestone_id = $2\` on its own.

## Ordering the columns

The rule of thumb, in order of priority:

- Equality columns first, and the most selective of them earliest.
- Range and \`ORDER BY\` columns last.
- Do not add a column the query does not mention just because it exists.

## Covering indexes

If every column the query needs is inside the index, Postgres can answer from the index
alone and skip the heap entirely — an *index-only scan*. \`INCLUDE\` adds payload columns
without making them part of the sort key:

\`\`\`sql
create index milestone_progress_cover_idx
  on milestone_progress (enrollment_id) include (status, confidence);
\`\`\`

> Index-only scans depend on the visibility map, so a table that is never vacuumed will
> quietly fall back to heap fetches. Free speed still has conditions.`,
    references: [
      ref(
        "r-0003",
        1,
        "https://www.postgresql.org/docs/current/indexes-multicolumn.html",
        "PostgreSQL Documentation — Multicolumn Indexes",
      ),
      ref(
        "r-0004",
        2,
        "https://use-the-index-luke.com/sql/where-clause/the-equals-operator/concatenated-keys",
        "Use The Index, Luke! — Concatenated Keys",
      ),
    ],
    quiz: {
      quiz_id: "q-0002",
      questions: [
        {
          id: "qq-0002-1",
          ordinal: 1,
          question_type: "multiple_choice",
          prompt:
            "Given an index on (enrollment_id, milestone_id, submitted_at), which query does it NOT usefully serve?",
          explanation:
            "The leftmost-prefix rule: a query that skips `enrollment_id` cannot use the index for lookup, because the index is sorted by that column first.",
          choices: [
            { id: "qc2-1-a", ordinal: 1, body: "where enrollment_id = $1", is_correct: false },
            {
              id: "qc2-1-b",
              ordinal: 2,
              body: "where enrollment_id = $1 and milestone_id = $2",
              is_correct: false,
            },
            { id: "qc2-1-c", ordinal: 3, body: "where milestone_id = $2", is_correct: true },
            {
              id: "qc2-1-d",
              ordinal: 4,
              body: "where enrollment_id = $1 order by milestone_id",
              is_correct: false,
            },
          ],
        },
        {
          id: "qq-0002-2",
          ordinal: 2,
          question_type: "short_answer",
          prompt:
            "What is the name for a scan that answers a query entirely from the index, without touching the table?",
          explanation:
            "An index-only scan. It needs every referenced column to be in the index, and it needs the visibility map to be current.",
          accepted_answers: ["index-only scan", "index only scan", "index-only"],
        },
        {
          id: "qq-0002-3",
          ordinal: 3,
          question_type: "multiple_choice",
          prompt: "Where do range and ORDER BY columns belong in a composite index?",
          explanation:
            "Equality columns first, range and sort columns last. A range column in the middle stops the columns after it from being used for lookup.",
          choices: [
            { id: "qc2-3-a", ordinal: 1, body: "First, before equality columns", is_correct: false },
            { id: "qc2-3-b", ordinal: 2, body: "Last, after the equality columns", is_correct: true },
            { id: "qc2-3-c", ordinal: 3, body: "It makes no difference", is_correct: false },
            { id: "qc2-3-d", ordinal: 4, body: "They cannot appear in a composite index", is_correct: false },
          ],
        },
      ],
    },
  },
  {
    id: "9a1f0e10-0001-4a00-8000-000000000003",
    ordinal: 3,
    title: "Partial indexes and the cost of writes",
    body: `A partial index indexes only the rows matching a predicate. When most of your
table is irrelevant to the query you care about, this is the cheapest win available.

\`\`\`sql
create index roadmaps_owner_idx
  on roadmaps (owner_id)
  where deleted_at is null;
\`\`\`

Soft-deleted Roadmaps are never listed, so they never need to be in the index. The index
stays smaller, stays hotter in cache, and costs nothing to maintain for rows that fall
outside the predicate.

## When Postgres will use it

The planner uses a partial index only when it can **prove** the query's predicate implies
the index's. In practice that means the query must contain a matching \`WHERE\` clause,
written in a form the planner recognises. \`deleted_at is null\` in the query matches
\`deleted_at is null\` in the index. \`not (deleted_at is not null)\` may not.

## The write side

Every index multiplies write cost. A table with six indexes does roughly seven writes per
row change, and \`UPDATE\` is worse than it looks: Postgres writes a new row version, and
unless the update qualifies for HOT it must add an entry to **every** index, even ones on
columns that did not change.

Things that follow from this:

- Bulk loads are dramatically faster if you drop indexes first and rebuild after.
- \`CREATE INDEX CONCURRENTLY\` avoids locking out writes, at the price of two table
  passes and the possibility of leaving an invalid index behind if it fails.
- An index nobody queries is a pure cost. \`pg_stat_user_indexes.idx_scan\` tells you
  which ones those are.

\`\`\`sql
select relname, indexrelname, idx_scan
from pg_stat_user_indexes
where idx_scan = 0
order by relname;
\`\`\``,
    references: [
      ref(
        "r-0005",
        1,
        "https://www.postgresql.org/docs/current/indexes-partial.html",
        "PostgreSQL Documentation — Partial Indexes",
      ),
      ref(
        "r-0006",
        2,
        "https://www.postgresql.org/docs/current/monitoring-stats.html",
        "PostgreSQL Documentation — The Cumulative Statistics System",
      ),
    ],
    quiz: null,
  },
  {
    id: "9a1f0e10-0001-4a00-8000-000000000004",
    ordinal: 4,
    title: "Indexing text: GIN, trigrams and full text",
    body: `B-trees cannot answer \`like '%needle%'\`. The leading wildcard destroys the
ordering the tree depends on, so Postgres falls back to a sequential scan and your search
box gets slow the week you get real data.

Two structures fix this, and they solve different problems.

## Trigram indexes, for fuzzy matching

\`pg_trgm\` breaks strings into three-character runs and indexes those.

\`\`\`sql
create extension if not exists pg_trgm;

create index roadmaps_title_trgm_idx
  on roadmaps using gin (title gin_trgm_ops);
\`\`\`

This makes \`ILIKE '%post%'\` and similarity search (\`title % 'postgres'\`) fast. It is
tolerant of typos, which is exactly right for a search-as-you-type field and exactly
wrong for ranked document search.

## Full text search, for documents

\`tsvector\` normalises words to their stems and drops stop words. Precompute it as a
generated column so it is never out of date:

\`\`\`sql
alter table milestones
  add column search_vector tsvector
  generated always as (to_tsvector('english', title || ' ' || body)) stored;

create index milestones_search_idx on milestones using gin (search_vector);
\`\`\`

| Need | Use |
| --- | --- |
| Typo-tolerant substring match | \`pg_trgm\` + GIN |
| Word-stemmed, ranked document search | \`tsvector\` + GIN |
| Prefix match only (\`like 'post%'\`) | plain B-tree, with \`text_pattern_ops\` |

That third row matters: a *trailing* wildcard preserves ordering, so a B-tree handles it
fine. Reach for GIN only when the wildcard leads.

> GIN indexes are slow to update and fast to read. \`fastupdate\` buffers writes into a
> pending list, which shifts the cost to whichever unlucky query triggers the flush.`,
    references: [
      ref(
        "r-0007",
        1,
        "https://www.postgresql.org/docs/current/pgtrgm.html",
        "PostgreSQL Documentation — pg_trgm",
      ),
      ref(
        "r-0008",
        2,
        "https://www.postgresql.org/docs/current/textsearch-indexes.html",
        "PostgreSQL Documentation — Full Text Search Indexes",
      ),
    ],
    quiz: {
      quiz_id: "q-0004",
      questions: [
        {
          id: "qq-0004-1",
          ordinal: 1,
          question_type: "multiple_choice",
          prompt: "Why can a plain B-tree not serve `where title like '%needle%'`?",
          explanation:
            "A B-tree is ordered by the start of the value. A leading wildcard means the query gives no prefix to descend on, so there is nothing to seek to.",
          choices: [
            { id: "qc4-1-a", ordinal: 1, body: "B-trees cannot index text at all", is_correct: false },
            {
              id: "qc4-1-b",
              ordinal: 2,
              body: "A leading wildcard leaves no prefix for the tree to seek on",
              is_correct: true,
            },
            { id: "qc4-1-c", ordinal: 3, body: "LIKE is never indexable in Postgres", is_correct: false },
            { id: "qc4-1-d", ordinal: 4, body: "The planner disables indexes for text columns", is_correct: false },
          ],
        },
        {
          id: "qq-0004-2",
          ordinal: 2,
          question_type: "short_answer",
          prompt: "Which extension provides trigram matching and the `%` similarity operator?",
          explanation:
            "pg_trgm. It ships with Postgres as a contrib module and needs CREATE EXTENSION before use.",
          accepted_answers: ["pg_trgm", "pgtrgm", "pg trgm"],
        },
        {
          id: "qq-0004-3",
          ordinal: 3,
          question_type: "multiple_choice",
          prompt: "You need word-stemmed, ranked search over long documents. What fits best?",
          explanation:
            "tsvector with a GIN index. Trigrams are for typo tolerance on short strings, not for stemmed and ranked document search.",
          choices: [
            { id: "qc4-3-a", ordinal: 1, body: "A B-tree on the body column", is_correct: false },
            { id: "qc4-3-b", ordinal: 2, body: "pg_trgm with a GIN index", is_correct: false },
            { id: "qc4-3-c", ordinal: 3, body: "A tsvector column with a GIN index", is_correct: true },
            { id: "qc4-3-d", ordinal: 4, body: "A BRIN index on the primary key", is_correct: false },
          ],
        },
      ],
    },
  },
  {
    id: "9a1f0e10-0001-4a00-8000-000000000005",
    ordinal: 5,
    title: "Diagnosing a slow query in production",
    body: `Everything so far was theory. This is the loop you actually run when something is
slow, in the order you run it.

## 1. Find out what is slow

\`pg_stat_statements\` ranks queries by total time. Sort by \`total_exec_time\`, not mean
— the query that takes 4 ms and runs ten million times is the problem, not the report
that takes nine seconds at 3 a.m.

\`\`\`sql
select calls, round(total_exec_time::numeric, 1) as total_ms, query
from pg_stat_statements
order by total_exec_time desc
limit 20;
\`\`\`

## 2. Get the real plan

\`\`\`sql
explain (analyze, buffers, verbose) select ...;
\`\`\`

Read it inside out. The things worth looking for, in order:

- **Estimated vs actual rows.** A row estimate off by 100x means the planner is choosing
  from bad information — usually stale statistics or a correlation it cannot see.
- **\`Rows Removed by Filter\`.** Rows fetched and thrown away are wasted I/O, and often
  say the index is missing a column.
- **Nested Loop with a large outer side.** Fine for ten rows, catastrophic for a million.
- **\`Buffers: read=\`** high relative to \`hit=\` means you are going to disk.

## 3. Change one thing

Add the index, or run \`ANALYZE\`, or rewrite the query — one of them, then re-plan. Two
changes at once means you learn nothing about either.

## What not to do

> Do not reach for \`SET enable_seqscan = off\`. It is a diagnostic that tells you what
> the planner would have done second, not a fix. Shipping it hides the real problem, which
> is nearly always a bad row estimate.

Nor should you add an index per slow query. Indexes overlap: an index on
\`(a, b)\` already serves queries on \`(a)\`, so the second one is dead weight.`,
    references: [
      ref(
        "r-0009",
        1,
        "https://www.postgresql.org/docs/current/pgstatstatements.html",
        "PostgreSQL Documentation — pg_stat_statements",
      ),
      ref("r-0010", 2, "https://explain.depesz.com/", "explain.depesz.com — plan visualiser"),
      ref(
        "r-0011",
        3,
        "https://www.postgresql.org/docs/current/using-explain.html",
        "PostgreSQL Documentation — Using EXPLAIN",
      ),
    ],
    quiz: null,
  },
];

/* ------------------------------------------------------------ roadmap two */

const oauthMilestones: MockMilestone[] = [
  {
    id: "9a1f0e10-0002-4a00-8000-000000000001",
    ordinal: 1,
    title: "Why OAuth 2.1 exists",
    body: `OAuth 2.1 is not a new protocol. It is OAuth 2.0 with the dangerous parts deleted
and the good practice made mandatory.

What it removes:

- The **implicit grant**, which returned tokens in the URL fragment where they leaked into
  history, logs and referrers.
- The **resource owner password credentials grant**, which required the client to handle
  the user's password — the exact thing OAuth was invented to avoid.

What it makes compulsory:

- **PKCE on every authorization code flow**, public and confidential clients alike.
- **Exact string matching on redirect URIs**. No wildcards, no prefix matching.

## The four roles

| Role | In this platform |
| --- | --- |
| Resource owner | The Learner |
| Client | The Learner's Agent |
| Authorization server | Supabase Auth |
| Resource server | Our Go API and MCP endpoint |

Keeping those four straight is most of understanding any OAuth diagram you will ever be
shown.`,
    references: [
      ref(
        "r-0101",
        1,
        "https://datatracker.ietf.org/doc/html/draft-ietf-oauth-v2-1",
        "IETF — The OAuth 2.1 Authorization Framework (draft)",
      ),
      ref("r-0102", 2, "https://oauth.net/2.1/", "oauth.net — OAuth 2.1"),
    ],
    quiz: {
      quiz_id: "q-0101",
      questions: [
        {
          id: "qq-0101-1",
          ordinal: 1,
          question_type: "multiple_choice",
          prompt: "Which grant type did OAuth 2.1 remove because tokens leaked through the URL?",
          explanation:
            "The implicit grant returned the access token in the fragment, where browser history, logs and referrer headers could all capture it.",
          choices: [
            { id: "qco-1-a", ordinal: 1, body: "Authorization code", is_correct: false },
            { id: "qco-1-b", ordinal: 2, body: "Implicit", is_correct: true },
            { id: "qco-1-c", ordinal: 3, body: "Client credentials", is_correct: false },
            { id: "qco-1-d", ordinal: 4, body: "Refresh token", is_correct: false },
          ],
        },
        {
          id: "qq-0101-2",
          ordinal: 2,
          question_type: "short_answer",
          prompt: "Which extension does OAuth 2.1 require on every authorization code flow?",
          explanation:
            "PKCE — Proof Key for Code Exchange. Optional in OAuth 2.0 for public clients, mandatory for all clients in 2.1.",
          accepted_answers: ["pkce", "proof key for code exchange"],
        },
        {
          id: "qq-0101-3",
          ordinal: 3,
          question_type: "multiple_choice",
          prompt: "In this platform, who is the OAuth client?",
          explanation:
            "The Learner's Agent is the client. The Learner is the resource owner; our Go API is the resource server.",
          choices: [
            { id: "qco-3-a", ordinal: 1, body: "The Learner", is_correct: false },
            { id: "qco-3-b", ordinal: 2, body: "The Learner's Agent", is_correct: true },
            { id: "qco-3-c", ordinal: 3, body: "The Go API", is_correct: false },
            { id: "qco-3-d", ordinal: 4, body: "Supabase Auth", is_correct: false },
          ],
        },
      ],
    },
  },
  {
    id: "9a1f0e10-0002-4a00-8000-000000000002",
    ordinal: 2,
    title: "PKCE, step by step",
    body: `PKCE closes one specific hole: an attacker who intercepts the authorization code
still cannot exchange it, because they do not hold the secret that generated the challenge.

## The flow

1. The client generates a random \`code_verifier\` — 43 to 128 unreserved characters.
2. It derives \`code_challenge = BASE64URL(SHA256(code_verifier))\` and sends that to the
   authorization endpoint with \`code_challenge_method=S256\`.
3. The user authorises. The server returns a code, having stored the challenge against it.
4. The client posts the code **and the original verifier** to the token endpoint.
5. The server hashes the verifier and compares. Mismatch means no token.

\`\`\`text
verifier   ──SHA256──▶ challenge ──▶ /authorize
                                        │
                                        ▼
code ◀──────────────────────────────────┘
  │
  └── code + verifier ──▶ /token ──▶ access_token
\`\`\`

The interception only yields the code, and the code alone is useless.

## Getting it wrong

- \`code_challenge_method=plain\` sends the verifier itself and buys nothing. Always S256.
- A verifier that is not cryptographically random is guessable, which is the whole game.
- Reusing a verifier across flows reintroduces the problem you were solving.`,
    references: [
      ref("r-0103", 1, "https://datatracker.ietf.org/doc/html/rfc7636", "RFC 7636 — PKCE"),
      ref("r-0104", 2, "https://oauth.net/2/pkce/", "oauth.net — PKCE"),
    ],
    quiz: null,
  },
  {
    id: "9a1f0e10-0002-4a00-8000-000000000003",
    ordinal: 3,
    title: "Audience binding and RFC 8707",
    body: `A token issued for one resource server must not be accepted by another. Without
that, a malicious API you authorised once can replay your token against an API you never
intended to reach — the **confused deputy** problem.

## The standard answer

RFC 8707 resource indicators: the client names the resource it wants a token for, and the
authorization server stamps it into the \`aud\` claim. The resource server rejects anything
whose \`aud\` is not itself.

\`\`\`http
POST /token
grant_type=authorization_code
&code=...
&code_verifier=...
&resource=https%3A%2F%2Fapi.example.com%2Fmcp
\`\`\`

## When the authorization server does not support it

Not every provider implements RFC 8707. Where the deployment has exactly one resource
server, a token-issuance hook that sets \`aud\` statically satisfies the same intent: a
token this project issues cannot have been minted for anyone else's API.

> The limitation is real and worth writing down: audience becomes static per project rather
> than per request. The day a second resource server appears behind the same authorization
> server, this breaks and real resource indicators become necessary.

Whichever route, the resource server's obligation is unchanged: **validate \`aud\` on
every request**, and reject rather than warn.`,
    references: [
      ref(
        "r-0105",
        1,
        "https://datatracker.ietf.org/doc/html/rfc8707",
        "RFC 8707 — Resource Indicators for OAuth 2.0",
      ),
      ref(
        "r-0106",
        2,
        "https://modelcontextprotocol.io/specification/basic/authorization",
        "Model Context Protocol — Authorization",
      ),
    ],
    quiz: null,
  },
  {
    id: "9a1f0e10-0002-4a00-8000-000000000004",
    ordinal: 4,
    title: "Protecting a resource server",
    body: `The resource server's job is small and unforgiving. On every request:

1. Pull the bearer token out of the \`Authorization\` header.
2. Verify the signature against the authorization server's JWKS, cached and refreshed on
   unknown \`kid\`.
3. Check \`exp\`, \`iss\` and \`aud\`. All three, every time.
4. Map \`sub\` onto your own user record. Never trust a user id the client supplied.
5. Authorise the specific action. Authentication is not authorisation.

## Telling clients where to go

\`/.well-known/oauth-protected-resource\` lets a client discover the authorization server
without configuration:

\`\`\`json
{
  "resource": "https://api.example.com/mcp",
  "authorization_servers": ["https://auth.example.com"],
  "bearer_methods_supported": ["header"]
}
\`\`\`

A 401 should carry \`WWW-Authenticate\` pointing at that document, so a client that arrives
with no token knows exactly what to do next.

## The failure mode to rehearse

Verifying the signature but not the audience is the most common mistake in this list, and
it is invisible until someone exploits it. A valid signature only proves the token is
genuine — not that it was genuinely meant for **you**.`,
    references: [
      ref(
        "r-0107",
        1,
        "https://datatracker.ietf.org/doc/html/rfc9728",
        "RFC 9728 — OAuth 2.0 Protected Resource Metadata",
      ),
      ref("r-0108", 2, "https://datatracker.ietf.org/doc/html/rfc7519", "RFC 7519 — JSON Web Token"),
    ],
    quiz: {
      quiz_id: "q-0104",
      questions: [
        {
          id: "qq-0104-1",
          ordinal: 1,
          question_type: "multiple_choice",
          prompt: "A resource server verifies a token's signature but not its `aud`. What is exposed?",
          explanation:
            "The confused deputy problem: a token minted for another API is accepted here, so any service the user authorised can replay it against this one.",
          choices: [
            { id: "qcp-1-a", ordinal: 1, body: "Nothing — a valid signature is sufficient", is_correct: false },
            {
              id: "qcp-1-b",
              ordinal: 2,
              body: "Tokens issued for other resource servers are accepted",
              is_correct: true,
            },
            { id: "qcp-1-c", ordinal: 3, body: "Refresh tokens stop rotating", is_correct: false },
            { id: "qcp-1-d", ordinal: 4, body: "PKCE verification is bypassed", is_correct: false },
          ],
        },
        {
          id: "qq-0104-2",
          ordinal: 2,
          question_type: "short_answer",
          prompt:
            "Which well-known path advertises a resource server's metadata to OAuth clients?",
          explanation:
            "/.well-known/oauth-protected-resource, defined by RFC 9728. It names the resource and the authorization servers that can issue tokens for it.",
          accepted_answers: [
            "/.well-known/oauth-protected-resource",
            ".well-known/oauth-protected-resource",
            "oauth-protected-resource",
          ],
        },
        {
          id: "qq-0104-3",
          ordinal: 3,
          question_type: "multiple_choice",
          prompt: "Which claim should map onto your own user record?",
          explanation:
            "`sub` is the stable subject identifier from the authorization server. A user id sent in the request body is attacker-controlled.",
          choices: [
            { id: "qcp-3-a", ordinal: 1, body: "`sub`", is_correct: true },
            { id: "qcp-3-b", ordinal: 2, body: "A `user_id` field in the request body", is_correct: false },
            { id: "qcp-3-c", ordinal: 3, body: "`jti`", is_correct: false },
            { id: "qcp-3-d", ordinal: 4, body: "`iat`", is_correct: false },
          ],
        },
      ],
    },
  },
];

export const MOCK_ROADMAPS: MockRoadmap[] = [
  {
    id: "1b7c9d20-0001-4b00-9000-000000000001",
    title: "Postgres indexing for application developers",
    goal: "Be able to read a query plan and decide, with evidence, which index to add.",
    created_at: "2026-08-03T09:12:00Z",
    updated_at: "2026-08-09T18:41:00Z",
    milestones: indexingMilestones,
  },
  {
    id: "1b7c9d20-0002-4b00-9000-000000000002",
    title: "OAuth 2.1 for API builders",
    goal: "Understand what changed from 2.0 and protect a resource server correctly.",
    created_at: "2026-08-07T14:05:00Z",
    updated_at: "2026-08-08T11:22:00Z",
    milestones: oauthMilestones,
  },
];

/* ------------------------------------------------------ a shared roadmap */

/**
 * Stands in for a Roadmap authored and published by someone else's Agent.
 *
 * The mock has exactly one account, so there is no second Learner to actually
 * author and publish this — it exists pre-published, reachable by its id at
 * `/shared?roadmap=…` regardless of sign-in or `content_authored` state,
 * which is what lets the sharing flow (view, enroll, study) be demoed without
 * a second browser.
 */
export const MOCK_SHARED_ROADMAP: MockRoadmap = {
  id: "1b7c9d20-0003-4b00-9000-000000000003",
  title: "Reading a Kubernetes Deployment manifest",
  goal: "Look at any Deployment YAML and know what each field actually controls.",
  created_at: "2026-08-05T10:00:00Z",
  updated_at: "2026-08-12T16:30:00Z",
  milestones: [
    {
      id: "9a1f0e10-0003-4a00-8000-000000000001",
      ordinal: 1,
      title: "Deployment, ReplicaSet, Pod",
      body: `A Deployment does not run your Pods directly. It owns a **ReplicaSet**, and the
ReplicaSet owns the Pods. Three layers, each responsible for one thing:

- **Pod** — one or more containers that always schedule together.
- **ReplicaSet** — keeps exactly \`replicas\` Pods matching a label selector alive.
- **Deployment** — manages a *history* of ReplicaSets, which is what makes rollouts
  and rollbacks possible: an old ReplicaSet is scaled to zero rather than deleted.

\`\`\`yaml
apiVersion: apps/v1
kind: Deployment
spec:
  replicas: 3
  selector:
    matchLabels: { app: api }
  template:
    metadata:
      labels: { app: api }
    spec:
      containers:
        - name: api
          image: registry.example.com/api:1.4.2
\`\`\`

\`selector\` and \`template.metadata.labels\` must match — that is the whole mechanism
that lets the ReplicaSet find its own Pods.`,
      references: [
        ref(
          "r-0201",
          1,
          "https://kubernetes.io/docs/concepts/workloads/controllers/deployment/",
          "Kubernetes Documentation — Deployments",
        ),
      ],
      quiz: {
        quiz_id: "q-0201",
        questions: [
          {
            id: "qq-0201-1",
            ordinal: 1,
            question_type: "multiple_choice",
            prompt: "What does a Deployment manage directly?",
            explanation:
              "A Deployment owns a history of ReplicaSets, not Pods directly — that history is what makes rollback possible.",
            choices: [
              { id: "qcs-1-a", ordinal: 1, body: "Pods", is_correct: false },
              { id: "qcs-1-b", ordinal: 2, body: "A history of ReplicaSets", is_correct: true },
              { id: "qcs-1-c", ordinal: 3, body: "Nodes", is_correct: false },
              { id: "qcs-1-d", ordinal: 4, body: "The container registry", is_correct: false },
            ],
          },
          {
            id: "qq-0201-2",
            ordinal: 2,
            question_type: "short_answer",
            prompt: "Which two fields must match for a ReplicaSet to find its own Pods?",
            explanation: "spec.selector and spec.template.metadata.labels.",
            accepted_answers: ["selector and labels", "selector and template labels"],
          },
        ],
      },
    },
    {
      id: "9a1f0e10-0003-4a00-8000-000000000002",
      ordinal: 2,
      title: "Rollouts and readiness",
      body: `A rollout replaces Pods gradually, controlled by \`strategy.rollingUpdate\`:

\`\`\`yaml
strategy:
  rollingUpdate:
    maxSurge: 1
    maxUnavailable: 0
\`\`\`

\`maxUnavailable: 0\` means capacity never drops during a rollout — the new Pod must
become **ready** before an old one is removed. That "ready" check is a **readiness
probe**, and skipping one is the single most common cause of a rollout that looks
successful but serves errors: Kubernetes has no way to know the new Pod is not
actually up yet.`,
      references: [
        ref(
          "r-0202",
          1,
          "https://kubernetes.io/docs/tasks/run-application/rolling-update-deployment/",
          "Kubernetes Documentation — Rolling Update Deployment",
        ),
      ],
      quiz: null,
    },
  ],
};

export function findRoadmap(roadmapId: string): MockRoadmap | undefined {
  return MOCK_ROADMAPS.find((roadmap) => roadmap.id === roadmapId);
}

export function findMilestone(
  roadmapId: string,
  milestoneId: string,
): { roadmap: MockRoadmap; milestone: MockMilestone } | undefined {
  const roadmap = findRoadmap(roadmapId);
  const milestone = roadmap?.milestones.find((item) => item.id === milestoneId);
  if (!roadmap || !milestone) return undefined;
  return { roadmap, milestone };
}
