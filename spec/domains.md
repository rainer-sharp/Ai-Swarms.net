# Subject areas: models with different focuses (draft)

**English** · [Deutsch](de/domains.md)

Status: **draft** of 2 Jan 2027, nothing in it is implemented unless § 1 says so. Open questions in § 7.

**Idea:** two models of similar strength achieve more together if they know **different** things. Someone asks for a program that posts invoices with VAT: a programming model writes clean code but may get the posting rules wrong; a finance model knows the rules but programs less well. Two programming models would help each other little here ([hypothesis 3](measurement-plan.md#hypothesis-3-different-focuses)).

## 1. What works today and what is missing

| Step | Today |
|---|---|
| Entering a subject area | possible: `skills: [general, domain.finance]`, strength via `strengths: {domain.finance: 8}` |
| Splitting (`decompose`) | the planner sees `domain.finance` in the list of skills and can use it for a subtask |
| Recognition | missing: a question about bookkeeping counts as `general`, accounting software in Python only as `code.python` |
| Separation | wrong: only the part before the dot is compared, so a model with `domain.medicine` counts as almost as suitable for `domain.finance` as one that knows finance |
| Two areas at once | missing: a request has exactly one skill |
| Cooperation | missing: no pattern in which the subject model supplies and checks the rules and the programming model the code |

## 2. Names

1. Subject areas are called `domain.<area>`. Shared basic vocabulary: `domain.finance` (accounting, taxes, insurance), `domain.law`, `domain.medicine`, `domain.engineering` (mechanical, electrical, construction), `domain.science`. Free names stay allowed.
2. **Areas are separate.** Below `domain`, only the same area or one of its refinements counts as related (`domain.finance` and `domain.finance.tax`), never a sibling. This applies to casting and to the competence profile, which otherwise falls back to the most measured skill of the same domain. For `code` the kinship stays: whoever programs well in Java is often useful in C#.
3. An agent without a matching area stays available through `general`, as today.

## 3. Recognition

1. A request keeps its one `skill` and MAY additionally get **one** subject area (`domain`). Accounting software in Python: `skill: code.python`, `domain: domain.finance`. A plain bookkeeping question: `skill: domain.finance`.
2. **Rules** first, as for the kind of task ([cooperation](cooperation.md) § 3.4): unambiguous technical terms decide alone, ambiguous words only together. In doubt, no area: a missed area costs the chance of a better answer, a wrong one brings an unsuitable model in.
3. **Router model**, if set: its schema gets a second field with the fixed list of areas and `none`. As today, only the node's own or a trusted model is asked.
4. The client MAY name the area itself (`X-SwarmAiNet-Domain`).
5. Without an agent that offers the area, recognition has no effect, and the request runs as today.
6. Examples with a minimum rate as in `TestRouteExamples`; requests without an area must never get one in the test set.

## 4. Sharing the work: pattern `consult`

For requests with a skill **and** a subject area for which different models are the best:

1. **Requirements** (subject model): the rules the solution has to follow, as a short numbered list with two to five check cases containing concrete numbers. No code. At most 1,500 tokens.
2. **Solution** (programming model): receives the request and the list, and writes the program.
3. **Review**, in parallel: the subject model checks the solution against its list – only the content, not the style. If a sandbox is available, the check cases run as well ([cooperation](cooperation.md) § 2.5). A model of another family than the programming model checks the code; that may be the subject model itself, then it stays at one review.
4. **Revision** only if flaws are found, by the programming model, once.

The check cases come from a model and may be wrong. A failed check case is therefore a hint for the revision and not proof, and it does not count as an objective signal for the competence profile.

**When not:** if the same agent is the best in both, `consult` is skipped; it would only repeat itself. “Better” follows the measured rating, if there is one, otherwise the statement (`strengths`, and a listed skill before `general`). The gap must be at least 2 levels of strength, otherwise the effort is not worth it.

**Effort:** about three to four calls instead of one, mostly short ones. The pattern is therefore off at first and only available as `swarmainet/consult`. Only if the measurement (§ 6) shows a benefit does the bandit get it as a recipe.

**Plain subject questions** need no new pattern: the subject model answers, a model of another family reviews.

## 5. Trust and limits

- **Privacy class** unchanged. Subject requests often contain personal data; recognition never widens the circle of models.
- **Self-declaration:** `domain.medicine` is a claim like every skill. In the open network, canaries cover only arithmetic and code today; an area without measured results from a foreign node MUST NOT displace an own or trusted model.
- **No advice:** tax, legal and medical answers can be wrong despite a review. The answer names the participating models, as today; whether an additional note is needed is open (§ 7).
- **Protocol:** the subtasks run with the existing roles and skills. No new message is needed.

## 6. Does it help? Measurement

Setups A, B and C of [hypothesis 3](measurement-plan.md#hypothesis-3-different-focuses). Required:

1. **A subject model** of similar strength to the programming model, and evidence that it really is better in its area. A model is not a finance expert because its name says so. First step therefore: both alone on subject questions. If the subject model is not clearly better, the comparison ends there.
2. **Tasks by others** that need both: subject questions whose solution is a calculation or a program with a checkable result. Candidates are public finance data sets with calculation tasks, for example FinQA; licence, difficulty and suitability still have to be checked.
3. Trial run with about 20 tasks, then a decision, as before.

**Order:** § 2 (separation) is a correction and makes sense on its own. § 3 follows. § 4 only once item 1 has found a suitable subject model; otherwise it would be a pattern without a use.

## 7. Open questions

1. Which areas matter first? Finance is the example; the vocabulary in § 2 is a suggestion.
2. Is there a local finance model of about 30 billion parameters that beats today's generalists in its area? If not, would a generalist with its own document search (laws, charts of accounts) be the better “subject model”?
3. Should the subject model see the finished program or only the results of its check cases? The latter is cheaper but finds fewer errors.
4. Does a note belong under tax, legal and medical answers?
