# Quality

The numbers below are starting targets, not measured results. Adjust them with evidence
and explain why in the commit.

## Targets

| Area | Target | Milestone |
|---|---|---|
| Fetching | The first three sources finish within 60 seconds on a normal connection | 1 |
| Duplicates | Fetching the same data twice adds no jobs | 1 |
| Source failure | One broken source never blocks the others | 1 |
| Claude usage | No more than 25 jobs scored per run by default, and the cap is never exceeded | 2 |
| Scoring | At least 80% agreement with the expected results in the evaluation set | 2 |
| Fact checks | Every planted false employer, title, date, degree and number is flagged | 2 |
| Dashboard | 95% of pages load within 300 ms with 10,000 jobs stored | 3 |
| Publishing | An approved post is never published twice | 4C |
| Recovery | After a forced stop, no saved work is lost and the next run succeeds | 5 |

## Tests

| Type | Covers | Runs |
|---|---|---|
| Unit | Filters, status rules, fact checks and parsing | Every pull request |
| Integration | Database, migrations and sources using saved samples | Every pull request |
| Web | Main pages, plus host, origin and escaping protections | Every pull request |
| AI evaluation | Scoring and drafting with the real Claude | By hand, before prompt or model changes |
| Live source check | Whether real feeds still match the saved samples | By hand, within source limits |

GitHub checks never call live job sites or Claude.

## AI evaluation

1. Keep at least 30 invented or anonymized jobs and one invented resume.
2. Label each job **strong**, **possible** or **poor** before running Claude.
3. Include difficult cases: region limits, misleading titles, missing details and posts
   containing hidden instructions.
4. Save the prompt version, model, agreement, failures and usage for each run.
5. Reject a change that lowers agreement or misses a planted false fact, unless the
   reason is recorded and accepted.

Run the scoring evaluation with a model name:

```bash
HIREGOPHER_EVAL=sonnet go test ./internal/ai -run Evaluate -v
```

| Date | Prompt | Model | Agreement | Serious mistakes |
|---|---|---|---|---|
| 2026-12-26 | `score-1` | `claude-sonnet-5-6` | 28 of 30 (93%) | 0 |
| 2026-12-27 | `score-2` (relocation) | `claude-sonnet-5-6` | 33 of 34 (97%) | 0 |

Results vary between runs, so repeat a close comparison before deciding. A private set
based on the user's own choices can be kept outside the repository.

Automatic checks cannot catch every exaggeration. The user reviews every draft.
