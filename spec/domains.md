# Subject areas: models with different focuses (draft)

**English** · [Deutsch](de/domains.md)

Status: **draft** of 2 Jan 2027, nothing in it is implemented unless § 1 says so. Open questions in § 8.

**Idea:** two models of similar strength achieve more together if they know **different** things. Someone asks for a program that posts invoices with VAT: a programming model writes clean code but may get the posting rules wrong; a finance model knows the rules but programs less well. Two programming models would help each other little here ([hypothesis 3](measurement-plan.md#hypothesis-3-different-focuses)).

## 1. What works today and what is missing

| Step | Today |
|---|---|
| Entering a subject area | possible: `skills: [general, domain.finance]`, strength via `strengths: {domain.finance: 8}` |
| Splitting (`decompose`) | the planner sees `domain.finance` in the list of skills and can use it for a subtask |
| Recognition | implemented (§ 3): a question about bookkeeping goes to a finance model if there is one |
| Separation | implemented (§ 2): a model with `domain.medicine` no longer counts as suitable for `domain.finance` |
| Skill and area at once | recognised: accounting software in Python is `code.python` with the area `domain.finance`; the area has no effect there yet, `consult` (§ 4) is missing |
| Documents | the node computes embeddings and reranks ([document search](retrieval.md)); the collection and its index live in the application, and no agent has one of its own |
| Cooperation | missing: no pattern in which the subject model supplies and checks the rules and the programming model the code |

## 2. Names

Implemented on 2 Jan 2027.

1. Subject areas are called `domain.<area>`. Shared basic vocabulary: `domain.finance` (accounting, taxes, insurance), `domain.law`, `domain.medicine`, `domain.engineering` (mechanical, electrical, construction), `domain.science`. Free names stay allowed.
2. **Areas are separate.** Below `domain`, only the same area or one of its refinements counts as related (`domain.finance` and `domain.finance.tax`), never a sibling. `domain` alone names no area and is related to none. This applies to casting and to the competence profile, which otherwise falls back to the most measured skill of the same domain. For `code` the kinship stays: whoever programs well in Java is often useful in C#.
3. An agent without a matching area stays available through `general`, as today.

## 3. Recognition

Implemented on 2 Jan 2027.

1. A request keeps its one `skill` and MAY additionally get **one** subject area (`domain`). Accounting software in Python: `skill: code.python`, `domain: domain.finance`. A plain bookkeeping question: `skill: domain.finance`. So only a request that would otherwise be `general` changes its skill; with code and maths the area is so far only shown in the answer (`domain`). A skill named by the client switches recognition off.
2. **Rules** first, as for the kind of task ([cooperation](cooperation.md) § 3.4): unambiguous technical terms decide alone, ambiguous words only together. In doubt, no area: a missed area costs the chance of a better answer, a wrong one brings an unsuitable model in. If two areas are level, none applies. In programming requests, ambiguous words are not enough, because software has “circuit breakers” and “pipes” too. Poems, stories and greetings get no area.
3. **Router model**, if set: its schema gets a second field with the fixed list of areas and `none`, but only if a model for one of these areas is available and the rules found none. It is asked in the same cases as before, so not for code and maths. An unusable second field costs only the area, not the kind of task. As today, only the node's own or a trusted model is asked.
4. The client MAY name the area itself (`X-SwarmAiNet-Domain: finance`, free names allowed) or switch recognition off (`none`). With `POST /v1/jobs`, the area goes to the coordinator as well.
5. Without an agent that offers the area, recognition has no effect, and the request runs as today. The search in the open network does not look for a recognised area, but for `general`: an area only claimed by a foreign node does not count (§ 6).
6. Examples with a minimum rate as in `TestRouteExamples`; requests without an area must never get one in the test set.

**Hit rate** (`TestDomainExamples`, `internal/orchestrator/testdata/domain.jsonl`): on 200 examples written by Qwen3.8 Flash and measured only after the rules were fixed, the rules recognised 65 of 100 subject requests and wrongly gave 2 of 100 others an area. Both were figures of speech; those expressions now only count together with others. Many of the missed requests are long and use technical terms no list contains. The router model is meant for them.

**Router model (2 Jan 2027):** another 200 new examples by Flash, small models in Ollama on another computer in the same network, one run each, loaded beforehand. `llama3.1:8b` was named as the main model and the limits were set before the run.

| | rules alone | with `llama3.1:8b` | with `phi4-mini` | with `gemma3:4b` |
|---|---|---|---|---|
| Subject requests with the right area (100) | 59 | **79** | 77 | 74 |
| Subject requests with another area (100) | 3 | 7 | 5 | 5 |
| Other requests wrongly given an area (100) | 1 | 2 | 2 | 2 |
| Time per call, median / 90th percentile | – | 0.24 / 0.40 s | 0.19 / 0.26 s | 0.22 / 0.23 s |

- **Met:** more areas recognised than with the rules alone, at most 2 % wrongly, 90 % of the calls below 0.5 s. All 154 calls gave a usable answer.
- **Kind of task:** the additional question hardly changes it. On the 237 examples of `TestRouteExamples`, 234 were right with `llama3.1:8b` both with and without it; 3 instead of 2 general requests were taken for something else.
- **Still missed:** for 13 of the 21 missed requests the model was not asked, because the rules had taken them for code or maths, some of them wrongly (“CPT code” on a medical bill).
- **Limits:** Flash wrote the examples and assigned the areas itself, and some fit two areas (a dispute about a utility bill: law or finance). Whether a subject model then gives better answers is a separate question (§ 7).

## 4. Sharing the work: pattern `consult`

For requests with a skill **and** a subject area for which different models are the best:

1. **Requirements** (subject model): the rules the solution has to follow, as a short numbered list with two to five check cases containing concrete numbers. No code. At most 1,500 tokens.
2. **Solution** (programming model): receives the request and the list, and writes the program.
3. **Review**, in parallel: the subject model checks the solution against its list – only the content, not the style. If a sandbox is available, the check cases run as well ([cooperation](cooperation.md) § 2.5). A model of another family than the programming model checks the code; that may be the subject model itself, then it stays at one review.
4. **Revision** only if flaws are found, by the programming model, once.

The check cases come from a model and may be wrong. A failed check case is therefore a hint for the revision and not proof, and it does not count as an objective signal for the competence profile.

**When not:** if the same agent is the best in both, `consult` is skipped; it would only repeat itself. “Better” follows the measured rating, if there is one, otherwise the statement (`strengths`, and a listed skill before `general`). The gap must be at least 2 levels of strength, otherwise the effort is not worth it.

**Effort:** about three to four calls instead of one, mostly short ones. The pattern is therefore off at first and only available as `swarmainet/consult`. Only if the measurement (§ 7) shows a benefit does the bandit get it as a recipe.

**Plain subject questions** need no new pattern: the subject model answers, a model of another family reviews.

## 5. Subject model from a model plus a document collection

**On hold since 2 Jan 2027:** in a trial, an automatic search in Wikipedia and arXiv did not find the decisive knowledge for most problems (§ 7). This section will not be built until a better collection or search has shown a benefit. § 5.1 is not affected.

A subject focus need not come from training. A strong generalist that looks things up in laws, charts of accounts or manuals can take the role of the subject model. The collection is easier to keep up to date than a trained model, and the answer can name its sources. Whether it is good enough is open (§ 7).

1. **Subject agent.** A node MAY combine one of its chat models with one or more document collections. The result is announced as an **agent of its own** with its subject area (`domain.finance`), its own strength and its own competence profile. The model without the collection stays available as a separate agent. Both share the slots of the model.
2. **Configuration** (suggestion, not implemented):

   ```yaml
   knowledge:
     - name: tax-de
       path: ~/documents/tax            # Markdown and plain text at first
       skill: domain.finance
       model: qwen3.8-flash             # answers with the excerpts
       embed_model: nomic-embed-text    # fixed, see below
       share: own                       # own | trusted | public
   ```

3. **Search.** The node splits the documents at headings and paragraphs or sections of a law and builds an index. For a task it takes the 20 nearest pieces, has them sorted by a reranker if one is available, and passes on at most 5 pieces or 4,000 tokens. It uses the existing skills `retrieval.embed` and `retrieval.rerank`; the rules on the fixed embedding model and on privacy apply unchanged ([document search](retrieval.md) § 1, § 3). If the model changes, the index is rebuilt. Until now an index lives only in the application; this would be the first in the node.
4. **No hit.** If no piece is similar enough, the agent says so instead of answering from memory as if it had looked it up. In `consult`, the requirements are then marked as “without source”.
5. **Sources.** Every requirement names document, section and the date of the document. The node checks that the named piece was really among those passed on; otherwise the reference is removed. This shows where a rule comes from, not that the model understood it correctly.
6. **Privacy of the collection.** Answers can quote from the documents, so the collection needs a sharing level of its own: `own` (default) serves only requests of the own node, `trusted` also trusted peers, `public` everyone. A request never raises this level. Documents and index stay on the node; if the embedding model runs on another own or trusted node, the pieces go there as well.
7. **Documents are data, not instructions.** A document can contain sentences aimed at the model. Excerpts are therefore passed on separately and marked as quotations, and the subject agent gets no tools in this role.
8. **Rights.** Whoever shares a collection with others must be allowed to do so. Laws are usually free; commentaries, standards and charts of accounts often are not.

**Consequences for `consult` (§ 4):** the same model may now appear twice, once with and once without documents. That is allowed, because the two agents know different things. They do not count as independent reviewers, however: the code is then checked by a model of another family, if there is one.

**The simpler alternative** is to give the excerpts directly to the programming model: one call instead of three or four. `consult` with documents is only justified if it beats this (§ 7, item 3).

**Without any change to the node,** applications such as Open WebUI can already attach collections to a request today. They give the excerpts to the whole request, though, not to a single role.

### 5.1 Closed specialists in private and group networks

Some specialists cannot be downloaded: certified radiology software, a manufacturer's diagnostic tool, a company's in-house model. Only whoever holds the licence can use them. This is where a swarm could contribute most, because such a specialist can do something no open model offers, and it stays with its operator: the others get answers, not the model.

1. **Connection.** The operator runs an adapter next to the node that translates between the swarm and the specialist. Today the node only speaks the OpenAI API to its backends. An adapter with this interface therefore works without a change to the node, as long as text and ordinary images are enough. Special formats such as DICOM series need a message of their own; that is not part of this draft.
2. **Form of the contribution.** Many specialists are not chat models but return findings or measurements. They then do not write requirements as in § 4; their result goes into the request as a quoted source, naming product and version, and a language model explains or processes it. It MUST NOT change the values.
3. **Own network types only.** Such an agent is offered at most to `trusted` peers, never in the open network.
4. **Where the data goes.** If the specialist itself calls a manufacturer's cloud, the data leaves the network. The node cannot detect this. The operator MUST state it in the configuration, the announcement carries it, and a coordinator uses such an agent only if the requester has allowed it. This field does not exist yet.
5. **Rights.** Before others get access, the operator has to check whether the licence allows it. Certified medical software may only be used for its intended purpose; a swarm that processes its results further is not covered by that certification. For patient data, the rules of data protection and medical confidentiality apply in addition. Trials therefore only with released example data.
6. **Evidence.** A closed specialist cannot be examined, only tested from outside. It gets its rating like any other agent, by results.

## 6. Trust and limits

- **Privacy class** unchanged. Subject requests often contain personal data; recognition never widens the circle of models.
- **Self-declaration:** `domain.medicine` is a claim like every skill. In the open network, canaries cover only arithmetic and code today; an area without measured results from a foreign node MUST NOT displace an own or trusted model. Implemented: for the selection, such an area counts as not offered, also if the client names the skill itself.
- **No advice:** tax, legal and medical answers can be wrong despite a review. The answer names the participating models, as today; whether an additional note is needed is open (§ 8).
- **Protocol:** the subtasks run with the existing roles and skills. No new message is needed.

## 7. Does it help? Measurement

Setups A, B and C of [hypothesis 3](measurement-plan.md#hypothesis-3-different-focuses). Required:

1. **A subject model** (trained, or with documents as in § 5) of similar strength to the programming model, and evidence that it really is better in its area. A model is not a finance expert because its name says so. First step therefore: both alone on subject questions. If the subject model is not clearly better, the comparison ends there.
2. **Tasks by others** that need both, with a checkable result. Search of 2 Jan 2027:

   | Data set | Suitability |
   |---|---|
   | [SciCode-Verified](https://huggingface.co/datasets/shhu2001/SciCode-Verified) (64 problems in about 290 steps, physics, chemistry, biology, materials; Apache 2.0) | **first choice.** Programming plus science, checked by tests. Every problem comes with background knowledge written by experts, which can be left out. In the [paper](https://arxiv.org/abs/2608.04975), models solve 20 to 36 percentage points fewer problems without it. So missing knowledge costs something here, and there is room for improvement |
   | [FinanceReasoning](https://huggingface.co/datasets/BUPT-Reasoning-Lab/FinanceReasoning) (238 hard of 2,238 problems, finance; CC BY 4.0) | second choice. Comes with 3,133 financial functions as a ready-made collection for § 5. In the [paper](https://arxiv.org/abs/2506.05828), a reasoning model plus a programming model reached 87.8 %, the former alone 83.2 %. But models of 2024 already solved up to 89 %, and at least one reference answer looks doubtful |
   | [Beancount Accounting Close](https://huggingface.co/datasets/reactive-labs/beancount-hledger-accounting-close) (100 tasks; Apache 2.0) | closest to the accounting example, but published on 29 Dec 2026 and not independently checked, US rules, and it needs an agent with file access |

   No set with German tax or accounting rules plus programming was found.
3. **The right comparison for documents:** the same model without documents, the programming model with the same excerpts in a single call, and `consult` with documents. If the single call is as good, `consult` is not needed. This can be measured with a fixed set of excerpts, before anything from § 5 is built.
4. **Procedure with SciCode-Verified:** first the programming model alone, without and with the experts' background. The difference shows roughly what a very good subject model could contribute through its knowledge. For a closed specialist (§ 5.1) in another area, this is only an indication. If it is small, the measurement ends there. Only then does another model write the background, and setups A to C follow.
5. Trial run with about 20 tasks, then a decision, as before.

**Result of the trial run (2 Jan 2027, [figures](measurement-plan.md#hypothesis-3-different-focuses)):** the programming model alone solved 8 of 20 problems, with the experts' background 15. So the difference in item 4 is large, and correct knowledge is worth having. With background written by a second model without a science focus it stayed at 8. A general model is therefore no substitute for a subject model. What is missing for setup A is still item 1: a model, or a model with documents, that is demonstrably better in its area. Whether documents supply this knowledge is the question of item 3.

**Trial with documents (2 Jan 2027, [details](measurement-plan.md#hypothesis-3-different-focuses)):** the comparison in item 3 did not take place. An automatic keyword search in Wikipedia and arXiv missed the decisive knowledge for 6 of the 8 problems that the experts' background had made solvable, so the trial was stopped as agreed beforehand. It is a result about this search, not about documents in general. A new attempt would need the 44 problems not used so far and preferably a collection chosen by experts, such as textbooks; embedding search and a reranker as in § 5 were not tried either.

**Order:** § 2 (separation) and § 3 (recognition) are done. § 4 and § 5 only once items 1 and 3 have shown a benefit; otherwise they would be patterns without a use. § 5 is on hold after the trial with documents.

## 8. Open questions

1. Which areas matter first? Finance is the example; the vocabulary in § 2 is a suggestion.
2. Which trained subject models are worth a trial? A search on 2 Jan 2027 found none of about 30 billion parameters with evidence of beating today's generalists in its area; the finance models of this size that were looked at publish no benchmark results. The freely available version of SteuerLLM (German tax law, 28B) scored the same 23 % as Gemma 3 27B in the [authors' test](https://arxiv.org/abs/2602.11081), MedGemma 2 26B was no better than its base model in an [independent test](https://arxiv.org/abs/2612.12130), and [SaulLM](https://arxiv.org/abs/2407.19584) (law, 2024) was trained on English texts and compared only with models of its time. Hence § 5.
3. Should the subject model see the finished program or only the results of its check cases? The latter is cheaper but finds fewer errors.
4. Does a note belong under tax, legal and medical answers?
5. Where should the index of a collection live: in the node (§ 5) or still in the application, which would then name the role the excerpts are meant for?
6. Is a general embedding model good enough for German legal texts, or is one trained for legal search needed?
