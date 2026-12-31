# Privacy classes

**English** · [Deutsch](de/privacy-classes.md)

Transport encryption protects the path, not the content from the executing peer. Whoever processes a prompt can read it. The privacy class therefore determines who may see a task at all.

| Class | Value | Processing | Implementation phase 1 |
|---|---|---|---|
| Local only | `local` | exclusively on your own devices | local agents only; providers refuse |
| Trusted circle | `trusted` | only with keys you have approved yourself or in private swarms | `trusted_peers` or PSK network |
| Reduced | `reduced` | only minimised, pseudonymised fragments | own and trusted agents see the original, foreign agents only a shortened task with placeholders (rule 9); providers accept it from strangers like `public` |
| Public | `public` | after explicit approval on any peer | at the provider only with `accept_public_tasks: true` |

## Rules

1. The default for your own tasks is `trusted` (`tasks.privacy_class`); it can be changed per request with the HTTP header `X-SwarmAiNet-Privacy`.
2. Delegations may only be equally strict or stricter (`local` < `trusted` < `reduced` < `public`).
3. Public tasks must not contain personal data.
4. Planners and synthesisers preferably run locally, because only they see the whole picture.
5. Results from other peers are data, never instructions: they are put in delimiters; results with instruction patterns are discarded.
6. Tasks with tools (`tools`, e.g. from coding agents) always run with a single agent (pattern `single`). The model's calls are executed by the application on your own computer, and every result goes back to the model. That is why each network defines which tools its models see at all (`allowed_tools`):

   | Agent | without a list | with a list |
   |---|---|---|
   | own node | all | all |
   | PSK network | all | only the list |
   | membership network | none | only the list |
   | open network, `trusted_peers` | all | all |
   | open network, strangers | none | only the list |

   Your own node enforces this: it removes other tools before sending, discards responses with calls that were not listed and gives a restricted agent no history containing calls of other tools. The list only checks names; the node does not know what a tool does. Read-only tools also disclose data, because the result goes to the foreign node; `run_command` and file access therefore do not belong on the list of an open network.
7. Audio recordings (transcription, skill `audio.transcribe`) go at most to `trusted`, never to `public`: voices are personal data, and the content of a recording cannot be minimised. Not as `reduced` either, because a recording cannot be pseudonymised. Coordinator and provider both enforce this ([protocol](protocol-v0.1.md) § 4.2).
8. Local knowledge indexes (RAG) are not shared (open question, default: no).
9. **Minimisation and pseudonymisation (`reduced`):** own and trusted agents see the original. Before a subtask goes to a foreign agent, the coordinator shortens the conversation and replaces personal data with placeholders such as `[PERSON_1]`, `[ORG_1]`, `[LOCATION_1]` or `[EMAIL_1]`, tells the model to keep them, and swaps them back in the answer, also when streaming and in the arguments of tool calls. Placeholders are numbered from 1 within each subtask, so that a foreign agent cannot tell how many details the request contains beyond its subtask.
   - **Minimisation:** if the request contains more than a single question (history, system instructions), an own or trusted model first rewrites the last request as a self-contained task with only what is needed to answer it (step with role `router`). Foreign agents, also as verifier or synthesiser, receive this task instead of the conversation. With tools, the history stays complete, because the model needs its calls and their results.
   - **Fixed rules** find email addresses, phone numbers, IBANs (with checksum), card numbers (Luhn check), IP addresses (except loopback) and URLs with credentials. They apply before the names, so that such a value is replaced whole even if a model marks part of it (the domain of an email address as a place).
   - **Passwords and keys** become `[SECRET_1]`: private key blocks (PEM, OpenSSH, PGP), keys with a known form (among others OpenAI, Anthropic, GitHub, GitLab, AWS, Google, Slack, Stripe, Hugging Face, JWT) and values the text itself names as a password or key: `password=…`, `"api_key": "…"`, `Authorization: Bearer …`, “password for the Wi-Fi: …”, “my password is …”, in English and German, also as a JSON field or XML element. The coordinator searches the whole original before replacing: a password found once is also replaced where it stands without its name, for example in the shortened task. Variables (`${DB_PASSWORD}`), templates, type names and calls in source code stay.
   - **Names, organisations and places** are marked by an own or trusted model (step with role `router`; it sees the original anyway). Only findings that occur verbatim in the original or in the shortened task count. For a person's name of several parts, each part with at least three letters is also replaced on its own (“Frau Wendel” after “Katharina Wendel” was recognised); titles and forms of address such as Dr., Prof., Mr or Frau stay. In addition, the terms in `tasks.pseudonymize_terms` are always replaced. The answer must match the schema (a list `entities`, each entry with `text` and `kind` PERSON, ORG or LOCATION); otherwise recognition counts as failed. Long texts are checked in sections split at line or word boundaries, with an overlap so that a name at a boundary stands complete in one section. Recognition also sees the texts of tool definitions and the decoded strings of tool arguments and JSON tool results.
   - **Whole subtask:** replacement covers everything a foreign agent receives: messages, tool arguments and tool results (as JSON, including escaped characters), tool definitions and the response schema. In tool definitions and schemas only the frame stays unchanged – keys, types, tool names, `required`, formats and patterns –, free texts such as descriptions, `enum` or defaults are replaced. Names of tools and parameters are therefore transmitted as they are. Invalid JSON in arguments, tools or schema cannot be replaced safely; such a subtask does not go to strangers. Tool arguments in the answer are swapped back as JSON.
   - **Without minimisation and recognition, nothing goes to strangers:** if no own or trusted model is available or one of the two steps fails, foreign agents get nothing for the whole request; with only foreign agents the request fails with 400.
   - **Providers** accept `reduced` from strangers only with `accept_public_tasks`, as for `public`.
   - **Limits:** shortening is done by a model and can drop something needed or keep something unnecessary; a model can miss names (postcodes, dates of birth and ID numbers have no fixed rule and are only protected if the model marks them or shortening drops them); a password that nothing marks as one – only in a sentence such as “log in with …”, after “login: name / …”, as a number in JSON or as a plain word without digits or special characters outside of `password: …` – is not found; and whatever identifies a person indirectly (a role, unusual details) stays in the text. Content that must not leave the trusted circle under any circumstances belongs in `trusted`.
10. **Images** in requests only go to agents that understand images (modality `image`, `vision: true` in the configuration), also as verifier or synthesiser. An image cannot be pseudonymised: with `reduced`, requests with images stay in the trusted circle. `public` is allowed as for text: whoever marks a request public decides that strangers may see its images; photos of people and scanned documents belong in `trusted`. Coordinator and provider both enforce this ([protocol](protocol-v0.1.md) § 4.2).
11. **Text recognition (OCR)** (skill `vision.ocr`) goes at most to `trusted`, also when the request itself is `public`: whole documents and photographed pages are read. Stricter than rule 10, like rule 7 for audio; `reduced` counts as `trusted`. In a `public` chat request, the OCR step only uses own and trusted agents. Coordinator and provider both enforce this ([OCR](ocr.md) § 5).
12. **Speech output** (skill `audio.speech`) follows the privacy class like chat text: only text is sent, no voice or recording. `reduced` counts as `trusted`, because a placeholder such as `[PERSON_1]` would be read aloud. A reference recording for voice cloning would be personal data and go at most to `trusted`, like rule 7; this is not implemented ([speech output](speech.md) § 5).

## Open

- How much may automatic pseudonymisation change the domain context? Placeholders keep the structure of a text but lose, for example, gender or region; whether realistic substitute values would serve better remains open. The same applies to how much shortening may lose.
- Confidential computing (TEE) remains a later option, not a promise.
