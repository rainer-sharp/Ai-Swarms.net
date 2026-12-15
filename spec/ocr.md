# Text recognition (OCR) through the swarm (phase 4)

**English** · [Deutsch](de/ocr.md)

Status: **implemented** on 15 Dec 2026, acceptance met except for the speed with two providers on one GPU (§ 8); measurements in § 7; discussion: [issue #10](https://github.com/rainer-sharp/Ai-Swarms.net/issues/10).

OCR turns scans, photographed pages, invoices and tables into text. Models that understand images (`vision: true`) can already read images in a chat request today. Small OCR models such as GLM-OCR (0.9 billion parameters) or DeepSeek-OCR (3 billion) read more exactly and faster, but they cannot chat: they only turn an image into text. In the swarm, they are a tool node, like embedding and reranking models ([retrieval](retrieval.md)).

**Goals**

1. `POST /v1/ocr` for images and PDFs, so that applications such as Open WebUI can have scanned documents turned into text through the swarm.
2. **OCR as a step of its own:** images in a chat request can first be read by an OCR agent, so that models without vision can also work with their content.
3. Documents stay in the trusted circle.

Unlike embeddings, OCR needs no fixed model: the result is text, and no index depends on which model produced it. Any OCR agent may take over from another.

## 1. Skill and agents

1. OCR agents carry the skill `vision.ocr`. It is a special skill like `retrieval.embed`: an agent that only has `vision.ocr` gets no chat tasks, because OCR models do not answer questions (§ 7: GLM-OCR answers a question about the total with an excerpt of the page). A general vision model MAY carry `vision.ocr` next to other skills and then gets both.
2. In the node configuration: `skills: [vision.ocr]` and `vision: true` (the skill implies it), optionally `ocr_prompt`, the instruction the provider sends with the image. Default: "Extract all text from this image exactly as written. Output only the text; write tables as Markdown." DeepSeek-OCR needs `Free OCR.`; GLM-OCR ignores the instruction (§ 7).
3. The client MAY name a model (`model` in the request); then only agents with this name are used. With `swarmainet`, the swarm chooses among all OCR agents. Since Open WebUI always sends `mistral-ocr-latest` (§ 6), names beginning with `mistral-ocr` count as `swarmainet`. An unknown name gives 404 with the available names.
4. No fingerprint: the same model reads the same image the same way (§ 7), and a different model gives the same text in a different form at worst.

## 2. Request and answer

There is no OpenAI standard for OCR. Open WebUI supports several external services; the one that fits a node is the format of the Mistral OCR API (engine *Mistral OCR*, with *use Base64*): one request with the document as a data URL, one answer with the text per page. The node therefore offers **`POST /v1/ocr`** in this format:

- **Request:** `model` (§ 1.3), `document` as `{"type": "document_url", "document_url": "data:application/pdf;base64,…"}` or `{"type": "image_url", "image_url": "data:image/png;base64,…"}`, optionally `pages` (list of page indices, from 0). `include_image_base64` and other fields are ignored. Links to other servers (`https://…`) are refused with 400: the node does not fetch documents from elsewhere.
- **Answer:** `pages[]` with `index`, `markdown` (the text as the model gives it), `images: []` and `dimensions` (`dpi`, `width`, `height` of the page image), in page order; `model`; `usage_info` with `pages_processed` and `doc_size_bytes`. In addition `swarmainet` with the agents involved, as for transcription.
- **Formats:** PDF and images as PNG, JPEG, WebP or GIF, as in chat ([protocol](protocol-v0.1.md) § 4.2). At most 50 pages and 32 MiB per request. With `pages`, the answer lists the chosen pages in page order, each once.
- **Errors:** 400 for unreadable input, too many pages or a page that does not exist; 413 for a document above 32 MiB or an image above 2.75 MiB (the limit of a subtask); 404 for an unknown model; 501 for a PDF on a node without `pdftoppm` (§ 3); 502 if no OCR agent is reachable or all fail.

The text is passed on unchanged: GLM-OCR writes tables as HTML and code as a Markdown code block (§ 7). Open WebUI stores both as text.

## 3. Splitting and distribution

- **PDFs:** the requesting node renders every page with `pdftoppm` (poppler-utils) at 150 dpi as JPEG with quality 90, as `ffmpeg` splits long recordings for transcription. Without `pdftoppm` (or `pdfinfo`, which counts the pages), images still work, PDFs give 501 with a hint. 150 dpi is enough for normal print; above about 200 dpi Ollama scales the image down anyway (§ 7). JPEG instead of PNG, because a scanned page as PNG took 1.45 s and 840 KB, as JPEG 0.04 s and 140 KB, with the same recognised text (§ 7); a page that would still be larger than the image limit of a subtask (2.75 MiB) is rendered again with quality 60.
- **One page, one part.** Parts are distributed by the same book as embeddings ([retrieval](retrieval.md) § 2): free slots and seconds per page across all requests, own agents first, at the end a second copy of slow pages if providers are free. If a provider fails, its page goes to another OCR agent; with `swarmainet` that may be a different model.
- **Too long:** the provider asks its backend with temperature 0 and at most 4096 output tokens. An answer cut off at this limit counts as failed (`finish_reason: length`): OCR models can fall into an endless repetition (§ 7, DeepSeek-OCR on an image without text). Since this depends on the page and not on the provider, the provider is not counted as failed; the page goes once to another OCR agent. If that also fails, or there is no other one, the page comes back with empty `markdown` and the cause in `swarmainet.page_errors`, so that the rest of the document is not lost.
- **Deadline:** `tasks.deadline_s` for the first page and 30 s more for every further page.
- **Text layer:** PDFs that already contain text are also rendered and read. Whoever chooses OCR in the application wants it; reading the text layer directly is an open question (§ 9).

## 4. OCR as a step in chat

Today, a chat request with images goes only to agents with vision; if there is none, the node answers with an error. New, set with `tasks.image_ocr`:

| Value | Behaviour |
|---|---|
| `fallback` (default) | If no agent that may take the request understands images, but an OCR agent is there, the node first has every image read and replaces it with its text (`[Text of image 1] …`). The request then goes to text models. |
| `always` | Every image is read first, and its text is added to the request in addition to the image. Vision agents see both, text models only the text. This helps small vision models that misread numbers. |
| `never` | as today |

- The OCR step appears in `swarmainet.steps` with the role `tool` and the OCR agent; it runs before routing and decomposition, so that both already see the text.
- If the OCR step fails, `fallback` answers with an error (without it nobody could read the image); `always` goes on with the images alone and says so in `limitations`.
- A request in which the user *only* wants the text of an image ("type this off", "what does the invoice say") is answered by the chat model as before, now with the text of the OCR step. Routing such a request directly to an OCR model would mostly fail: the model cannot follow an instruction (§ 1.1). Recognising such requests with the router model is an open question (§ 9).

## 5. Privacy and protocol

- **At most `trusted`**, also when the chat request is `public`: whole documents and photos of pages are sent. This is stricter than rule 10 of the [privacy classes](privacy-classes.md) for images in chat and like rule 7 for audio; the implementation adds it as a rule of its own. With `/v1/ocr`, `public` gives 400 and `reduced` counts as `trusted`. In a `public` chat request, the OCR step only uses own and trusted agents; if there are none, it is skipped.
- New optional fields, compatible as in [protocol](protocol-v0.1.md) § 4.2:

| Field | Contents |
|---|---|
| `AgentInfo.ocr` | `true` for agents with `vision.ocr`; only nodes that understand `ProposePayload.ocr` announce it, and a coordinator sends OCR tasks only to such agents. An older node that lists `vision.ocr` as a free tag gets none |
| `ProposePayload.ocr` | `{"mime": "…", "data": <base64>}`: one image instead of `messages`, at most 2.75 MiB (`MaxImageBytes`); the text comes back in `result.content` |

- A provider MUST refuse: OCR to an agent without `vision.ocr` (`agent erkennt keinen text`, "agent does not recognise text"), chat to an agent that only has `vision.ocr` (`agent erkennt nur text (ocr)`), OCR with `public` or from a requester outside the trusted circle (`ocr nur im vertrauten kreis`), an empty or too large image or an unknown format (`bild zu groß oder in unbekanntem format`), and a task that carries `ocr` together with `embed`, `rerank`, `audio` or `image_gen` (`ocr-auftrag mit weiterem auftrag zugleich`). It sends the image with its `ocr_prompt` to its backend's chat as `image_url`, temperature 0, at most 4096 output tokens. OCR tasks are not streamed.
- Credit by `prompt_tokens` and `completion_tokens` as reported by the backend; a page costs about 400 to 4,000 prompt tokens (§ 7).

## 6. Gateway, remote access and configuration

- `POST /v1/ocr` on the gateway and, with a client key, at the remote address ([remote access](remote-access.md) § 6). The request body may be up to about 44 MiB (32 MiB of document in Base64).
- Not listed in `GET /v1/models`; status (`ocr_models`) and web interface show name and providers, as for embeddings.
- Configuration example (Ollama):

```yaml
backends:
  - name: ollama
    url: http://127.0.0.1:11434/v1
    models:
      - name: glm-ocr:bf16
        family: glm
        skills: [vision.ocr]
        vision: true
        context: 8192
        offer: true
```

- In Open WebUI: *Admin Settings → Documents → Content Extraction Engine* *Mistral OCR*, base URL `http://127.0.0.1:7711/v1` (or the remote address), any key or the client key, *use Base64* on. Open WebUI only sends PDFs this way; other files keep the default extractor.

## 7. Measurements

Measured on 15 Dec 2026 with Ollama 0.40.19 on a GPU server, called directly over the LAN through the OpenAI API (`/v1/chat/completions`, image as data URL, temperature 0). Test images generated with known text: an invoice (German, table, umlauts, amounts; 1240 × 1754), the same invoice as a scan (tilted by 1.5°, grey, noise, blurred, JPEG at quality 60, 900 × 1290), a table with 7 rows, two paragraphs of English text in small print, 7 lines of Go code, an image without text. Checked was whether the known strings appear in the output (14 for the invoice, 28 table cells), for the English text the similarity of the whole text. These are checks of the function, not a quality comparison; real scans, handwriting and photos were not measured.

| Model | Result |
|---|---|
| GLM-OCR (`glm-ocr:bf16`, 0.9B, 2.5 GB) | everything read: invoice 14/14, scan 14/14, table 28/28 (as an HTML table), English text identical, code 7/7 (as a Go code block); 0.3 to 2.6 s per image after loading; the same image twice gives the same text. Instruction without effect (“Text Recognition:” and “Table Recognition:” give the same output); a question about the total gives an excerpt of the page instead of an answer; an image without text gives a short description |
| DeepSeek-OCR (`deepseek-ocr`, 3.3B, 6.4 GB) | with `Free OCR.`: invoice 14/14, scan 10/14 (the price column is missing), table 28/28, code 5/7, 0.6 to 2 s. With the Markdown instruction of the model card: invoice 1/14. Image without text: 7,251 tokens of repetition until the limit, 47 s; with `max_tokens` 1024 another time 3 tokens |
| Qwen3-VL 4B (`qwen3-vl:4b`, general vision model with thinking) | reads correctly (invoice 14/14, scan 13/14, table 28/28), but thinks first: 10 to 53 s and 700 to 3,500 tokens per image; code image without a result after 10 minutes. Thinking could not be switched off through the OpenAI API (`reasoning_effort: none`, `think: false`). Unsuitable as an OCR agent; a variant without thinking was not tested |
| Resolution (GLM-OCR, A4 page from a PDF) | 100, 150, 200 and 300 dpi: 1,279, 2,791, 4,047 and 4,047 prompt tokens, always 14/14, 1.6 to 3.8 s. Ollama scales larger images down, so more than 200 dpi brings nothing |
| Several requests at the same time | 4 requests to GLM-OCR at once: all correct, finished after 6.4 to 8.1 s; Ollama queues them and refuses none |
| Page images as JPEG instead of PNG (during the acceptance, § 8) | 20 scanned pages at 150 dpi: PNG 21 MB, 1.45 s per page on the requesting node; JPEG with quality 90 6.6 MB, 0.04 s; the same known strings recognised (323 of 335), the text identical on 19 of 20 pages. On three clean digital pages the text was identical |

**Consequences for the draft:** GLM-OCR as the recommended model; a limit for output tokens with `finish_reason: length` as a failure (§ 3); the instruction per model in the configuration (§ 1.2); 150 dpi (§ 3); OCR models never get chat tasks (§ 1.1).

## 8. Acceptance

**Met on 15 Dec 2026**, except for the speed with two providers. Setup: two provider nodes on a VM, both with GLM-OCR (`glm-ocr:bf16`) in Ollama on **the same** GPU server; the requesting node with Qwen3.8 Flash (without vision) and Open WebUI 0.14 on a third computer; all trusting each other, connected over the LAN. Test document: 20 generated scanned pages (invoices, tables, German and English text; tilted, noisy, blurred) with 335 known strings.

| Requirement | Result |
|---|---|
| Tests: OCR only to agents with `vision.ocr`, OCR-only agents get no chat, failover of a page, a cut-off answer counts as failed and the page comes back empty, page order kept, `public` refused at coordinator and provider, links refused, no OCR tasks to older peers or strangers, remote access only with a key; OCR step in chat with `fallback`, `always` and `never` | `internal/orchestrator/ocr_test.go`, `internal/node/ocr_test.go`, `internal/gateway/ocr_test.go`, `internal/backend/ocr_test.go`, `internal/remote` |
| Text as with a direct call | 20 of 20 pages identical to a direct call of the same model (PNG pages); 323 of 335 known strings, the same as directly; pages split 12 and 8 between the providers |
| Time at most 60 % of one provider | **not met in this setup:** 29.9 to 32.0 s with two providers, 48.5 s with one (62 to 66 %); both providers share one GPU, which Ollama serves one request after another. Directly, one after another, the pages took 44.2 s |
| Failover | the first provider stopped during the 20 pages: all 20 pages with the same text, 2 parts moved to the other provider, 46 s |
| Open WebUI with *Mistral OCR* via the node | the 20 pages read in 34 s, 323 of 335 known strings in the stored text; 3 of 3 questions about the content (an invoice total, an invoice number by date, a value in a table) answered correctly with a source |
| Chat with an invoice image, only text models (`fallback`) | correct total (3,361.26 €) in 7.9 s; steps: GLM-OCR as `tool`, then Flash |
| Latency | one page as an image: 0.886 s instead of 0.863 s directly, +23 ms in the median of 10 |
| Errors | link 400, unknown model 404 with the available names, page that does not exist 400, `text/plain` 400, `public` 400 |

**What the acceptance changed:** the first run took 60 s instead of 32 s, because the node rendered the scanned pages as PNG, 1.45 s per page before the first page was sent. Pages are now rendered as JPEG (§ 3).

## 9. Open questions

1. Read PDFs with a text layer directly (`pdftotext`) instead of rendering them? Faster and exact, but then the choice of OCR in the application would be overruled.
2. Convert HTML tables in the output to Markdown? Language models read both; for now unchanged.
3. Should the router model recognise "only the text of this image, please" and answer it with the OCR text directly, without a chat model?
4. TIFF, which scanners often produce: convert on the requesting node or refuse?
5. Positions of text on the page (DeepSeek-OCR can return boxes): not needed for document search; leave out for now.
