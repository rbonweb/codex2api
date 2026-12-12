# Upstream sync log

This fork tracks [james-6-23/codex2api](https://github.com/james-6-23/codex2api) (`upstream`, branch `main`). This file records the last upstream commit reviewed and what was taken from it, so the next sync only has to look at newer commits.

## How to check for new upstream commits

```bash
git remote add upstream https://github.com/james-6-23/codex2api.git   # once
git fetch upstream main
git log --oneline --no-merges <last reviewed commit>..upstream/main
```

Port only what applies to this fork: it is Codex (ChatGPT) only, English only, and keeps its own audio, release and deployment code. Skip upstream changes for Claude, Grok, Antigravity/Gemini, relay accounts, `/v1/messages`, `/v1beta`, `/v1/videos`, Chinese-only text and upstream release notes. Cherry-pick with `git cherry-pick -n`, translate any Chinese comments, and add a row below.

## Last reviewed

| Field | Value |
|---|---|
| Upstream commit | `cb0a3a86` (upstream `main` head when reviewed, v3.2.8) |
| Upstream commit date | 2026-12-12 UTC |
| Reviewed on | 2026-12-12 |
| Fork point (first fork commit's upstream base) | `20e4b399` (upstream v3.1.3, 2026-11-04) |

## History

### 2026-12-12: upstream `ca8f0f11..cb0a3a86` (v3.2.7 to v3.2.8)

41 non-merge commits reviewed (10 ported: 3 taken, 7 adapted; 25 skipped; 6 deferred to the owner). The last reviewed commit is `cb0a3a86`. Owner rules kept: prompt replay stays declined, the fork's Codex-only, English-only scope applies, and the fork's own changes win where upstream touched the same code. Usage-log IP location features are skipped.

| Upstream commit | Date (UTC) | Subject | Decision |
|---|---|---|---|
| `4cbb4521` | 2026-12-04 17:08 | feat(proxy): forward x-codex-exclude-stream-fields and isolate WS reuse (#948) | Adapted: `X-Codex-Exclude-Stream-Fields` forwarding ported (executor and wsrelay). The WS reuse isolation lives in `proxy/openai_responses_ws.go`, which the fork does not have, so it is not ported. |
| `ac965b8f` | 2026-12-04 19:41 | feat(proxy): allow disabling /v1/chat/completions globally and per API key (#807) | Adapted: global switch and per-key `chat_completions_policy` ported to backend, Settings and API Keys UI. The Settings row has no channel filter (Codex-only). Locale keys added to en and zh; zh-TW not updated. |
| `1ce3703e` | 2026-12-04 21:56 | feat(frontend): unify account detail and quick config into a single drawer | Skipped (visual redesign). |
| `5e983cc0` | 2026-12-04 22:49 | feat(frontend): redesign account edit modals across all six channels | Skipped (visual redesign, multi-channel). |
| `69c86b98` | 2026-12-04 23:09 | feat(frontend): redesign documentation page layout and UI polish | Skipped (visual redesign). |
| `90e11bd5` | 2026-12-05 00:22 | feat(frontend): redesign intelligence check page layout and UX | Skipped (visual redesign). |
| `8ccc4725` | 2026-12-05 02:19 | feat(frontend): complete i18n for monitor/intelligence pages and add lazy zh-TW/ja locales | Skipped (follows the redesign; fork's locale files kept). |
| `7ebc4f1a` | 2026-12-05 02:19 | feat(frontend): add macOS and Windows logos to docs OS switcher | Skipped (follows the docs redesign). |
| `9a8e056a` | 2026-12-05 02:30 | test(frontend): drop stale Escape after detail/quick-config drawer merge | Skipped (follows the drawer merge). |
| `ccbf1ad2` | 2026-12-05 09:32 | docs(changelog): v3.2.7 | Skipped (upstream release notes). |
| `749e4b2d` | 2026-12-05 11:13 | ci: skip checks for changelog and README updates | Taken (README path ignores in `pr-check.yml` and `security-scan.yml`). |
| `1068e3e9` | 2026-12-05 13:00 | feat(kiro): 登录建号时补齐账号邮箱 | Skipped (Kiro). |
| `e3b9eafb` | 2026-12-05 13:16 | fix(kiro): 修正邮箱补齐链路的四处遗漏 | Skipped (Kiro). |
| `756af801` | 2026-12-05 13:26 | fix(kiro): 导入解析读取 idToken 以启用邮箱兜底 | Skipped (Kiro). |
| `ba010aef` | 2026-12-05 16:39 | feat(proxy): add standard API identity mode for Responses accounts | Deferred to the owner. Depends on `proxy/openai_responses_ws.go`, which the fork removed. |
| `f8ac583c` | 2026-12-05 16:50 | fix(proxy): key WebSocket identity scopes per process | Deferred to the owner (same file dependency as `ba010aef`). |
| `c72c851c` | 2026-12-05 17:19 | fix(proxy): address API identity review findings | Deferred to the owner (same file dependency as `ba010aef`). |
| `f4d5af79` | 2026-12-05 17:36 | fix(proxy): preserve active responses on expired sockets | Deferred to the owner (same file dependency as `ba010aef`). |
| `45414011` | 2026-12-05 17:52 | fix(proxy): hand off parent sockets to waiting continuations | Deferred to the owner (same file dependency as `ba010aef`). |
| `42a91f0e` | 2026-12-05 21:41 | feat(i18n): localize server messages and admin API responses | Skipped (fork is English-only). |
| `f360f9ee` | 2026-12-06 07:19 | fix(i18n): address PR #964 review findings | Skipped (follows `42a91f0e`). |
| `5e2ac4d7` | 2026-12-06 07:36 | feat(proxy): expose key-scoped reasoning levels in model discovery | Deferred to the owner. Uses grok helpers the fork does not have and changes `model_capabilities`. |
| `a06caf9b` | 2026-12-06 19:44 | fix(proxy): fail over Claude credit-balance rejections | Skipped (Claude). |
| `a030d54d` | 2026-12-06 20:04 | fix(proxy): address credit-balance failover review findings | Skipped (Claude). |
| `9416f5dc` | 2026-12-07 00:56 | docs(changelog): v3.2.8 | Skipped (upstream release notes). |
| `1ea9afc2` | 2026-12-07 01:26 | feat(proxy): align x-codex-installation-id with the outbound body | Adapted: installation-ID sync ported to `proxy/codex_installation_pins.go`, `proxy/executor.go` and `proxy/wsrelay/executor.go`. |
| `95daeff8` | 2026-12-07 10:31 | fix(kiro): 账号判重增加邮箱维度，修复登录与导入产生重复账号 | Skipped (Kiro). |
| `5138bf25` | 2026-12-07 11:35 | docs(kiro): 对齐判重邮箱维度的注释与文档 | Skipped (Kiro). |
| `8b276b96` | 2026-12-07 20:22 | fix(proxy): keep official Codex web_search access fields | Taken (`external_web_access`, `indexed_web_access`, `search_content_types` added to the translator allow-list; comment translated). |
| `f32bfa56` | 2026-12-07 20:49 | feat(usage): record upstream HTTP phase timing before first token | Adapted: connect, sent, header and first-token phases ported as one change with `74903dcc` and `acd2b8a4` (`proxy/upstream_phase_timing.go`, usage-log columns, UI tooltip, en and zh locale keys). zh-TW not updated. |
| `74903dcc` | 2026-12-07 21:13 | fix(usage): measure post-header phase from the same origin and round | Adapted (part of the phase timing port above). |
| `acd2b8a4` | 2026-12-07 21:32 | fix(usage): mark upstream first token per round and fix fixture cleanup | Adapted (part of the phase timing port above). |
| `d304f14d` | 2026-12-09 08:40 | fix(antigravity): rewrite refused DSH sentence and stop rotating on request-level bare 429 | Skipped (Antigravity). |
| `6934e215` | 2026-12-09 09:09 | fix(antigravity): address review on #974 | Skipped (Antigravity). |
| `c593d7d7` | 2026-12-09 11:18 | fix(relay): stable prompt_cache_key for Chat Completions on OpenAI Responses relays | Skipped (relay accounts). |
| `2d3440bd` | 2026-12-09 22:00 | fix(relay): stable prompt_cache_key for Messages on OpenAI Responses relays | Skipped (relay accounts). |
| `a0591053` | 2026-12-10 18:41 | no-openspecfeat: show offline IP locations in usage logs | Skipped (usage-log feature). |
| `73f942fe` | 2026-12-10 19:15 | no-openspecfix: filter reserved IP locations and ship licenses | Skipped (usage-log feature). |
| `a05caadd` | 2026-12-11 07:24 | refactor(usage): download IP location data in-app instead of embedding it | Skipped (usage-log feature). |
| `f673d80d` | 2026-12-11 07:32 | fix(security): bump Go to 1.26.12 and golang.org/x/net to v0.64.0 | Taken (Go 1.26.12 and module bumps; the Dockerfile keeps the fork's alpine base tag). |
| `ecc9133f` | 2026-12-12 11:47 | fix(config): reject non-canonical account IDs in installation pins | Adapted: canonical account ID check added to installation pin parsing, with the fork's tests. |

### 2026-12-04: upstream `8ecd1860..ca8f0f11` (v3.2.0 to v3.2.6)

73 non-merge commits reviewed (12 taken, 13 adapted, 48 skipped). The last reviewed commit is `ca8f0f11` (2026-12-03 01:50 UTC). Owner rules for this sync: prompt recording and replay and its follow-ups stay declined (2026-12-01); the fork's own changes and fixes win when upstream touched code the fork already changed. Calls where the fork's behavior was kept are written as "Adapted: kept ...".

| Upstream commit | Date (UTC) | Subject | Decision |
|---|---|---|---|
| `dea5c64a` | 2026-11-26 00:43 | fix(frontend): render agent-message tags in prompt request replies | Skipped (prompt recording and replay, owner declined 2026-12-01). |
| `a4b779d3` | 2026-11-26 00:48 | fix(frontend): keep fenced code inside agent-message quotes and handle self-closing tags | Skipped (prompt recording and replay, owner declined 2026-12-01). |
| `0cf4cda5` | 2026-11-26 01:02 | fix(frontend): address review feedback on agent-message formatter | Skipped (prompt recording and replay, owner declined 2026-12-01). |
| `66dfe1e7` | 2026-11-26 01:14 | fix(frontend): handle same-line fences and invalid fence info strings in agent-message formatter | Skipped (prompt recording and replay, owner declined 2026-12-01). |
| `3483fcd9` | 2026-11-20 04:38 | fix(admin): include Team 5x in Codex Team filter | Taken. |
| `a337520c` | 2026-11-26 18:46 | docs(changelog): v3.2.1 | Skipped (upstream release notes). |
| `253fc478` | 2026-11-26 19:37 | fix(proxy): stop replaying requests with invalid input images | Adapted: the handler test runs on the fork's Resin Codex fixture instead of the relay store; the Chinese doc hunks became an English paragraph in `docs/CONFIGURATION.md`. |
| `4ce8423c` | 2026-11-26 19:36 | fix(accounts): include observed Codex Business windows in pool forecasts | Taken. |
| `5113e7b9` | 2026-11-26 19:36 | fix(accounts): omit unchanged groups when saving account settings | Taken. |
| `64595bdc` | 2026-11-27 01:39 | fix(update): avoid upgrade alerts for incomparable custom builds | Adapted: kept fork's release source (`rbonweb/codex2api`, cache key `codex2api_latest_release_fork`); the new popover test uses them. |
| `db4952f0` | 2026-11-27 01:48 | fix(auth): require verified recovery before releasing native Codex 401s | Adapted: relay and Claude branches dropped, messages in English. |
| `e45050e7` | 2026-11-27 01:49 | fix(accounts): preserve OAuth identity conflicts across folder import batches | Taken (Chinese text translated). |
| `8fab136b` | 2026-11-27 02:08 | fix(auth): preserve cooldown extensions and retry superseded error clears | Adapted: relay and Claude branches dropped. |
| `a2ec31f0` | 2026-11-27 05:59 | refactor(portal): share the account reset-credit balance badge | Taken. |
| `7eb42f1e` | 2026-11-27 06:45 | feat(portal): show account renewal and quota details with consistent card actions | Taken (Claude and relay hunks dropped, Chinese text translated). |
| `eb4b636b` | 2026-11-27 07:27 | fix(portal): preserve known quota reset deadlines | Taken. |
| `15acd62d` | 2026-11-27 13:57 | fix(accounts): guard folder import batch limit and partial failure handling | Taken. |
| `24570aa8` | 2026-11-27 14:57 | feat(claude): add independent OAuth keepalive and harden token refresh (#934) | Skipped (Claude). |
| `c9dac8ff` | 2026-11-27 15:47 | feat(opencode): add OpenCode Go and Zen upstream channel (#921) | Skipped (OpenCode). |
| `f20bbe3b` | 2026-11-27 17:55 | feat(branding): redesign adaptive 3D glass logo and login routing hero | Skipped (upstream branding; the fork has its own). |
| `19511249` | 2026-11-27 18:11 | feat(branding): refine login gateway backdrop, adaptive README banners, and archive logo concepts | Skipped (upstream branding and README). |
| `b032d782` | 2026-11-27 18:41 | fix(admin): don't count keyless probes toward login lockout; show lockout on login page | Taken. |
| `68496ea4` | 2026-11-27 21:04 | fix(security): update CSP hash for revised inline theme script | Skipped (hash belongs to upstream's redesigned theme script, which is not ported). |
| `4db0613e` | 2026-11-27 23:11 | `feat(ui): redesign OpenCode modal and elevate global UI with Beautiful Studio theme` | Skipped (OpenCode, and a full visual redesign on pages the fork changed). |
| `ff07d078` | 2026-11-27 23:29 | `feat(ui): elevate Image Studio portal and workbench UI` | Skipped (visual redesign). |
| `5017d310` | 2026-11-27 23:31 | test(frontend): expect studio as the bootstrap fallback palette | Skipped (follows the redesign). |
| `6185d59a` | 2026-11-27 23:40 | test(frontend): locate the status badge by its new data-slot | Skipped (follows the redesign). |
| `c8474afe` | 2026-11-27 23:45 | `feat(pricing): elevate Model Pricing UI and include default Claude channel models` | Skipped (visual redesign, Claude). |
| `c096c348` | 2026-11-27 23:53 | feat(ui): redesign Proxies management page layout and styling | Skipped (visual redesign). |
| `3f6251bc` | 2026-11-27 23:54 | fix(ui): center fullscreen and page loading transitions | Skipped (follows the redesign). |
| `97e6c850` | 2026-11-28 00:04 | docs(changelog): v3.2.2 | Skipped (upstream release notes). |
| `54a90d44` | 2026-11-28 12:26 | feat(ui): add system update modal with release notes and metadata | Skipped (built on upstream release notes and its release source; the fork keeps its own). |
| `de2c2f9b` | 2026-11-28 14:28 | feat(ui): redesign dashboard and usage analytics with enriched chart telemetry | Skipped (visual redesign). |
| `c5a4a362` | 2026-11-28 14:28 | feat(ops): redesign operations overview UI and surface runtime guards telemetry | Skipped (visual redesign). |
| `a751d0ee` | 2026-11-28 14:59 | feat(ui): polish usage logs table, custom date range picker, and ultra crystal badge | Skipped (visual redesign). |
| `ba8a7dc9` | 2026-11-28 16:07 | feat(ui): redesign settings page with top command dock, studio cards, and rich interactions | Skipped (visual redesign of a page the fork changed; its quick-search hunks were also left out of the settings ports below). |
| `53f777c2` | 2026-11-28 16:25 | fix(ui): fix sidebar, topbar, channel switcher, and mode menu alignment (#936) | Skipped (follows the redesign). |
| `8e319fbf` | 2026-11-28 15:38 | feat(antigravity): opt-in system prompt as first user turn | Skipped (Antigravity). |
| `3d7419e6` | 2026-11-28 17:12 | fix(proxy): preserve streamed tools and usage and fail over on exhausted quotas | Adapted: only the Chat translator part is ported (partial tool arguments on a max_output_tokens stop, reasoning token details and `total_tokens` in Chat usage); the Grok, OpenCode, Antigravity/Gemini and Anthropic bridge changes, their tests and docs are skipped. |
| `243ca22e` | 2026-11-28 18:23 | feat(ui): redesign API keys page with studio command layout and edit drawer | Skipped (visual redesign). |
| `81fe72b7` | 2026-11-28 18:33 | docs(changelog): v3.2.3 | Skipped (upstream release notes). |
| `309831c6` | 2026-11-28 18:58 | fix(ui): show up-to-date status on Docker releases and align API keys browser tests | Skipped (follows the update modal and redesign). |
| `e2fa4a03` | 2026-11-28 19:00 | docs(changelog): v3.2.4 | Skipped (upstream release notes). |
| `ba9f0f8c` | 2026-11-29 03:37 | fix(antigravity): seed sessions before moving system and neutralize before obfuscation | Skipped (Antigravity). |
| `a968b739` | 2026-11-29 06:11 | fix(antigravity): keep code-block samples intact when neutralizing identity | Skipped (Antigravity). |
| `8d10d769` | 2026-11-29 13:40 | fix(api-keys): use fixed weekly periods and preserve gifted reset schedule | Adapted: comments and docs translated; the zh-TW locale only takes the reset and limit strings, not upstream's unrelated redesign keys. |
| `c54bbd94` | 2026-11-29 15:27 | fix(claude): forward the auto mode classifier beta for OAuth | Skipped (Claude). |
| `01a9da81` | 2026-11-30 08:57 | fix(admin): 限制远程账号迁移的管理密钥发送范围 | Taken (error strings translated). |
| `669ade8f` | 2026-11-30 09:29 | fix(admin): 按 IDNA 比较迁移重定向主机名 | Taken (error strings translated). |
| `ac9737b1` | 2026-11-30 09:43 | feat(images): support cover fitting for public 2K and 4K output | Skipped (superseded: the fork's own exact-size implementation `9d7713c5` already covers the size and `upscale_fit` behavior and conflicted with it). |
| `ade77f6d` | 2026-11-30 09:45 | Normalize fit only when a target canvas is present | Skipped (follow-up of `ac9737b1`). |
| `54dfa995` | 2026-11-30 09:52 | fix(admin): 纯 ASCII 主机名跳过 IDNA 转换 | Taken (error strings translated). |
| `fa6add36` | 2026-11-30 11:49 | feat(codex): add per-plan default model allowlists | Adapted: Claude, relay, Grok and Antigravity parts and the settings quick-search UI dropped; `SelectionOptions` gained only a `Model` field; new `codex_plan_model_allowlists` column is parameter 131 of the fork's hand-numbered settings upsert. |
| `b00e691c` | 2026-11-30 12:11 | feat(codex): sync per-account model allowlists automatically and in bulk | Adapted: same drops as above; `reloadSchedulerSettings` returns early without a database; new `codex_model_auto_sync_mode` column is parameter 132; the fork's pool and statement-cache settings untouched. |
| `fa832343` | 2026-11-30 12:57 | fix(antigravity): normalize Codex identity openers and add structured 429 diagnostics (#939) | Skipped (Antigravity). |
| `60eda78d` | 2026-11-30 14:23 | feat(images): redesign image studio workspace, gallery, prompt library, and history UI | Skipped (visual redesign of pages the fork changed). |
| `833150ec` | 2026-11-30 14:38 | feat(opencode): select account models from the upstream catalog (#921) | Skipped (OpenCode). |
| `e94f2100` | 2026-11-30 14:39 | docs(changelog): v3.2.5 | Skipped (upstream release notes). |
| `eb1b1d94` | 2026-11-30 17:05 | docs: polish README and core documentation | Skipped (README and docs are the fork's own). |
| `e28a5172` | 2026-11-30 20:23 | fix(database): advance credential_generation on OAuth credential updates (#881) | Adapted: the relay-account hunk (`UpdateOpenAIResponsesAccount`) is dropped. |
| `a0d9bd4b` | 2026-12-01 15:23 | fix(proxy): preserve delivered identity on HTTP Responses relay stream breaks | Skipped (relay accounts only). |
| `7036b532` | 2026-12-01 15:22 | fix(accounts): preserve API key allowlists on scheduler saves | Adapted: the fork keeps `APIKeyMultiSelect` inline in `Accounts.tsx`, so the option-type change was applied there; the unit test fixture supplies the Codex fields the fork's handler always sends. |
| `54cb8630` | 2026-12-01 15:48 | feat(prompt): unify inspection controls and scope retained evidence | Skipped (prompt recording and replay, owner declined 2026-12-01). |
| `cba62cca` | 2026-12-01 18:57 | 修复 OpenCode 账号删除无反应 | Skipped (OpenCode, Chinese-only). |
| `d5d31c8a` | 2026-12-01 19:48 | ci(render): trigger Render deploy directly from docker-image workflow | Skipped (upstream deployment). |
| `8c343db4` | 2026-12-01 19:54 | fix(frontend): upgrade react-router-dom to 7.18.7 for security advisories | Adapted: only the `react-router-dom`, `react-router` and `set-cookie-parser` entries changed; upstream's `react-markdown` and `remark-gfm` belong to the skipped prompt replay UI. |
| `73b1a5cf` | 2026-12-01 22:59 | test(admin): persist credentials for batch model sync fixtures | Adapted: fits the fork's two-value paged accounts fixture (no Grok rows). |
| `e84ffab7` | 2026-12-01 23:43 | fix(admin): report the recording scope applied on this replica | Skipped (prompt recording, owner declined 2026-12-01). |
| `2c1560db` | 2026-12-02 00:35 | fix(kiro): 频率限流连续命中才冷却，映射 Kiro 不接受的工具调用 ID | Skipped (Kiro). |
| `c826b007` | 2026-12-02 20:12 | fix(antigravity): stop sending both model and agent in API-key Interactions requests | Skipped (Antigravity). |
| `a823753f` | 2026-12-02 21:38 | fix: resolve settings page icon misalignment and selected border clipping | Skipped (belongs to the settings page redesign). |
| `7f29ac51` | 2026-12-03 01:15 | feat(images): support native Codex image generation and edits | Adapted: kept fork's Postgres batch insert (`QueryExecModeExec`, bind-parameter row cap derived from `usageLogInsertColumnCount`, now 75 columns), pool settings and the removal of the outer `response.model` and New API effective-model inference in the image path; relay, Grok, video and Claude keepalive pieces and the settings quick-search UI left out; relay cases of the native test dropped. |
| `ca8f0f11` | 2026-12-03 01:50 | docs(changelog): v3.2.6 | Skipped (upstream release notes). |

### 2026-11-26: upstream `9676bfe8..8ecd1860` (v3.1.4 to v3.2.0 and later)

115 non-merge commits reviewed. Decisions: "Taken" is ported as is (Chinese comments, docs and messages translated), "Adapted" needed changes for this fork (Codex only, UTC time rule, own schema), "Skipped" is not ported, with the reason. Pairs that cancel each other and release-note commits are listed as skipped.

| Upstream commit | Date (UTC) | Subject | Decision |
|---|---|---|---|
| `24616381` | 2026-11-05 05:46 | fix(proxy): device stabilization no longer overrides a forced Codex UA | Taken. |
| `1d9c1801` | 2026-11-05 12:13 | fix(antigravity): isolate Argon quota cooldowns from Gemini | Skipped (Antigravity). |
| `5772bacf` | 2026-11-05 12:27 | test(antigravity): cover Argon family-only cooldown admission | Skipped (Antigravity). |
| `231e2ea1` | 2026-11-05 12:41 | fix(antigravity): retain quota metadata family fallback | Skipped (Antigravity). |
| `34b490f8` | 2026-11-06 02:15 | fix(usage): record request completion time in usage_logs.created_at | Adapted. The usage log insert has no `video_seconds` column in this fork (71 columns instead of 72). |
| `0aa0dff6` | 2026-11-07 03:20 | fix(deps): upgrade compression dependencies to fix the vulnerability check | Taken (brotli 1.2.7, klauspost/compress 1.20.2). |
| `ad6bfd7b` | 2026-11-07 15:13 | feat(intelligence): add per-source automatic check switches | Skipped (per-channel switches for Claude, Grok and Antigravity sources; this fork only checks Codex accounts). |
| `b68edde9` | 2026-11-07 15:42 | fix(intelligence): address source switch review findings | Skipped (follow-up of `ad6bfd7b`). |
| `9093c1f5` | 2026-11-07 15:54 | fix(intelligence): preserve auth fences and native Grok failures | Skipped (Grok and Antigravity source handling). |
| `461ef666` | 2026-11-09 00:58 | fix(antigravity): auto-recover identity revalidation quarantine and retry transient userinfo transport errors (#863) | Skipped (Antigravity). |
| `d5f911ae` | 2026-11-09 02:02 | fix(antigravity): address CodeRabbit review on transport retry scope and prior subject verification | Skipped (Antigravity). |
| `496a7136` | 2026-11-09 04:31 | fix(antigravity): preserve principal transition fence across repeated refreshes and exclude TLS cert verification errors | Skipped (Antigravity). |
| `32cc6ac8` | 2026-11-09 05:43 | fix(antigravity): move pending subject cleanup to ReplaceAccountCredentialsCAS and preserve transition fence on failure | Skipped (Antigravity). |
| `c00a513a` | 2026-11-11 04:33 | perf(admin): keep the account list off the usage-log scan | Adapted. Applied to the paged Codex account list; the Antigravity and Claude pages are not taken, tests use Codex accounts. |
| `6297304e` | 2026-11-11 04:54 | fix(admin): resume stats polling when an account tab becomes visible | Adapted. Applied to the Codex Accounts page only. |
| `c71b9e2b` | 2026-11-11 05:03 | fix(claude): recover Claude OAuth after a transient 401 | Skipped (Claude). |
| `8d94c787` | 2026-11-11 08:01 | fix(auth): stop re-arming the 5h cooldown from a stale snapshot after the window resets | Taken. |
| `ac67214c` | 2026-11-11 08:04 | feat(images): add support for gpt-image-2.6 model family | Taken. |
| `415896d2` | 2026-11-11 08:52 | fix(images): allow OpenAI Responses relay (api key) accounts in image generation | Skipped (relay accounts). |
| `c7a71125` | 2026-11-11 10:19 | fix(accounts): convert New API balance from quota units to USD | Skipped (New API). |
| `07213471` | 2026-11-11 11:25 | refactor: address CodeRabbit review comments | Skipped (follow-up of the Claude 401 fix `c71b9e2b`: Claude handler and scoped model catalog diagnostics). |
| `6f0b26b9` | 2026-11-11 12:01 | refactor: address CodeRabbit review comments | Taken (a 100% usage snapshot with an already passed reset time no longer arms the premium 5h cooldown). |
| `a6aa5da9` | 2026-11-11 12:02 | refactor: address CodeRabbit review comments | Skipped (image replay for OpenAI Responses relay accounts). |
| `6bd2600e` | 2026-11-11 12:02 | refactor: address CodeRabbit review comments | Skipped (relay account balance). |
| `7a7a12c2` | 2026-11-11 12:02 | refactor: address CodeRabbit review comments | Skipped (Antigravity and Claude account pages). |
| `df3a72f7` | 2026-11-11 14:17 | fix(auth): retry lost usage-limit cooldown clears so stale 7d cooldowns cannot resurrect | Taken. |
| `f992fecf` | 2026-11-11 14:45 | refactor: retain failed error clear for usage-frame retry | Taken. |
| `f07387d7` | 2026-11-11 19:48 | fix(intelligence): fall back to crypto.getRandomValues when randomUUID is unavailable on insecure origins | Taken (`createUUID`, also used by the key portal). |
| `1cff410b` | 2026-11-11 21:17 | fix(security): bump Go to 1.26.11 | Taken (the Dockerfile keeps this fork's alpine tag). |
| `63865f1b` | 2026-11-11 22:27 | fix(intelligence): automatic degradation checks wait for recovery when an account is rate limited or out of quota (#868) | Adapted. Antigravity and Grok quota gates dropped, single detector model, new messages and label in English; runner tests use a local TLS fixture in a child process for the fixed chatgpt.com target. |
| `b9d6a675` | 2026-11-12 09:03 | test(images): restore pricing before snapshot assertions | Taken (test only). |
| `811ad451` | 2026-11-12 09:07 | docs(changelog): v3.1.5 | Skipped (upstream release notes; this fork has its own changelog). |
| `5d8e6ff2` | 2026-11-13 05:05 | fix(pricing): recognize -xhigh suffix in Antigravity Gemini alias mapping | Skipped (Antigravity/Gemini). |
| `1856d546` | 2026-11-13 17:37 | feat: add scoped account usage to key portal | Adapted. Channel and upstream-type checks for Grok, Antigravity and Claude removed, video billing import dropped, API errors in English. |
| `d25c7636` | 2026-11-13 20:35 | fix(frontend): show route-aware public portal titles | Taken. |
| `9c311dc7` | 2026-11-13 20:52 | docs(changelog): v3.1.6 | Skipped (upstream release notes). |
| `8f654f38` | 2026-11-14 05:18 | refactor: unify portal account cards and simplify resets | Adapted (same Codex-only changes as `1856d546`). |
| `49dd97e2` | 2026-11-14 05:37 | fix: preserve permission saves across edit tabs | Taken. |
| `265f3da0` | 2026-11-15 14:00 | fix(proxy): normalize OpenMausBot client fingerprints | Adapted. Only the scaffolding normalizer used for content-session seeds is taken; the Antigravity request rewrites (`antigravity_gemini.go`, `antigravity_responses.go`) are not. |
| `c4d36fdd` | 2026-11-15 14:17 | fix(proxy): narrow identity rewrite and preserve schema literals | Adapted (normalizer part only; the identity rewrite and schema literal handling are Antigravity-only and not taken). |
| `9e9fe44d` | 2026-11-15 14:40 | perf(proxy): keep fingerprint normalization off the hot path | Adapted (marker pre-check taken, Antigravity call sites not). |
| `0b3678dc` | 2026-11-15 14:56 | fix(proxy): tighten identity and code-span matching | Adapted (code-span matching taken, identity matching not). |
| `be68eec3` | 2026-11-15 15:19 | fix(proxy): bound inline code scans by paragraph and fence | Adapted (taken in the normalizer). |
| `c4d97e5c` | 2026-11-15 15:29 | fix(proxy): follow CommonMark blank lines and fence info strings | Adapted (taken in the normalizer). |
| `7976b9b5` | 2026-11-15 21:02 | feat(kiro): add Kiro credentials, token refresh and control plane | Skipped (Kiro). |
| `cca18538` | 2026-11-15 21:02 | feat(kiro): serve Messages, Responses and Chat through Kiro | Skipped (Kiro). |
| `d4d6ebc5` | 2026-11-15 21:02 | feat(kiro): admin import/export, sign-in, sync and account tooling | Skipped (Kiro). |
| `9880f9d3` | 2026-11-15 21:02 | feat(kiro): Kiro accounts page and channel settings | Skipped (Kiro). |
| `ed1e9776` | 2026-11-15 21:02 | docs(kiro): document the Kiro channel and credit kiro.rs | Skipped (Kiro). |
| `21f64033` | 2026-11-16 00:56 | feat(proxy): normalize OpenCode client fingerprints | Adapted (OpenCode marker and brand obfuscation in the normalizer; Antigravity identity rewrite not taken). |
| `0c95d947` | 2026-11-16 07:18 | fix(kiro): harden credential refresh and account tooling | Skipped (Kiro). |
| `d11ca484` | 2026-11-16 07:18 | fix(kiro): align protocol bridge with kiro.rs and honor client controls | Skipped (Kiro). |
| `1db75564` | 2026-11-16 14:44 | fix(images): record upstream self-reported model into usage stats | Skipped (targets model mapping done by New API relay channels). |
| `3d726923` | 2026-11-16 16:17 | fix(kiro): address second-round review on refresh, decoding and schemas | Skipped (Kiro). |
| `0d6721bb` | 2026-11-16 18:02 | fix(kiro): preserve credentials and enforce safe model contracts | Skipped (Kiro). |
| `6369834e` | 2026-11-16 18:51 | fix(images): keep lifecycle model observation in non-stream usage log | Skipped (follow-up of `1db75564`). |
| `2959c2d2` | 2026-11-16 19:42 | fix(kiro): advertise channel-wide image input and clarify upgrades | Skipped (Kiro). |
| `524d0dac` | 2026-11-16 14:49 | feat(kiro): normalize Kiro plans and expose account-page facets | Skipped (Kiro). |
| `f6ae6bde` | 2026-11-16 14:49 | feat(kiro): full-featured Kiro accounts page | Skipped (Kiro). |
| `cf583d7d` | 2026-11-16 16:24 | fix(kiro): address review on the Kiro accounts page | Skipped (Kiro). |
| `18b51695` | 2026-11-16 18:10 | fix(kiro): preserve account key restrictions during edits | Skipped (Kiro). |
| `d68d92d5` | 2026-11-16 19:56 | fix(kiro): retain failed selections and guard current detail requests | Skipped (Kiro). |
| `266daea6` | 2026-11-17 02:35 | feat(codex): add opt-in official request compatibility | Taken (docs and comments translated). |
| `c09cdd11` | 2026-11-17 02:39 | test(codex): restore Resin egress state after wire probes | Taken (test only). |
| `38dcad27` | 2026-11-17 03:41 | fix(proxy): preserve Chat developer role | Taken. |
| `fedae0c8` | 2026-11-17 09:40 | fix(kiro): fix Student account model catalog sync, credit cooldown follows upstream quota | Skipped (Kiro). |
| `af9f2e02` | 2026-11-17 12:54 | fix(kiro): queue quota sync per account | Skipped (Kiro). |
| `6ff3831c` | 2026-11-17 13:19 | fix(kiro): credit cooldown does not override error state, verify cooldown age on release | Skipped (Kiro). |
| `f5242155` | 2026-11-18 05:26 | Support the gpt-6.2-astra and gpt-6.2-sol models | Taken (comments translated). |
| `52a7d646` | 2026-11-18 05:51 | security: allow the picomatch ReDoS advisory (GHSA-fc5q-39xc-vjpf) | Skipped (the allowlist entry is removed again by `0267d0b3`, so the net change is nil). |
| `5e65c4c9` | 2026-11-18 06:11 | Raise the built-in Codex CLI version to 0.170.0 and allow the gpt-6.2 series | Taken. |
| `a1404168` | 2026-11-18 07:29 | Fix three CodeRabbit review findings | Taken. |
| `100810dd` | 2026-11-18 07:46 | Resolve the Ultrafast multiplier for historical usage logs by record billing time | Taken. |
| `0267d0b3` | 2026-11-18 09:05 | fix(frontend): guard picomatch against repeated wildcard backtracking | Taken (hash-pinned install and build hook; Tailwind moves to devDependencies so the production audit stays clean). |
| `49667f36` | 2026-11-18 09:30 | feat(accounts): bind timezone when creating Codex accounts (#890) | Adapted. The new-account field validates the zone with this fork's `findTimezoneOption` instead of the Claude helper. |
| `9da7d942` | 2026-11-18 09:40 | docs(changelog): v3.1.7 | Skipped (upstream release notes). |
| `2c80212c` | 2026-11-18 11:53 | fix(admin): align account usage windows with official 5h/7d resets | Taken. |
| `72cd1790` | 2026-11-19 00:43 | fix: show the effective quota pause window and reset time | Taken. |
| `7eb7bfe4` | 2026-11-19 00:59 | Read account pause status and reset times from one live snapshot | Taken. |
| `63b4281b` | 2026-11-19 11:33 | fix(proxy): preserve recognized Codex client UA in preserve mode | Taken. |
| `56d930ba` | 2026-11-19 11:39 | fix(codex): choose the outbound UA by client compatibility settings first | Skipped (reverted by `72d1d888`). |
| `72d1d888` | 2026-11-19 11:46 | Revert "fix(codex): choose the outbound UA by client compatibility settings first" | Skipped (cancels `56d930ba`). |
| `18855cfd` | 2026-11-19 19:09 | fix(frontend): prevent account mode menu labels from truncating (#901) | Adapted (the Accounts page hunk applied by hand). |
| `3f8e32c5` | 2026-11-19 20:15 | docs(changelog): v3.1.8 | Skipped (upstream release notes). |
| `4b471c8a` | 2026-11-20 07:39 | feat(antigravity): merge the Gemini 4 Neon/Carbon/Hydrogen thinking tiers | Skipped (Antigravity/Gemini). |
| `7be6db90` | 2026-11-20 07:46 | test(frontend): Gemini 4 tiers do not belong in the frontend fallback model list | Skipped (Antigravity/Gemini). |
| `3a7d8717` | 2026-11-20 11:21 | fix(usage): merge usage before and after an API key rename by key ID | Taken. |
| `0d2b585f` | 2026-11-21 11:49 | fix(codex): keep forwarding stream_options.reasoning_summary_delivery (fixes #905) | Taken. |
| `6b4d7b9f` | 2026-11-21 12:58 | fix(codex): strict mode rejects a non-string reasoning_summary_delivery | Taken. |
| `8974f966` | 2026-11-21 15:23 | test(proxy): cover request_country passthrough in Codex Responses (#904) | Taken (test only). |
| `38c71458` | 2026-11-18 14:00 | fix(codex): parse client platform from UA preview | Taken. |
| `2c9bb5b9` | 2026-11-17 07:28 | fix(codex): preserve UUIDv7 source times with legacy cutover | Taken. |
| `9f937d98` | 2026-11-21 15:59 | feat(codex): allow pinned account headers to follow CLI versions | Taken (`CodexAccountCustomHeaders` drops the relay and non-Codex checks). |
| `c6836088` | 2026-11-21 15:59 | feat(admin): add multiple daily inspection quiet periods | Adapted. Upstream evaluates the periods in Beijing time (UTC+8); here they are stored and evaluated in UTC and the editor converts to and from the browser time zone. Messages and docs in English. |
| `3fad4d7c` | 2026-11-21 17:26 | feat(antigravity): complete the account scheduling settings and unify the edit dialog style | Skipped (Antigravity). |
| `d8e1981f` | 2026-11-21 19:46 | docs(changelog): v3.1.9 | Skipped (upstream release notes). |
| `cd06612d` | 2026-11-22 15:05 | feat(prompt-filter): record requests and expose task replay APIs | Skipped (owner declined, 2026-12-01). New 8,800-line feature that stores full prompts and responses, with Langfuse export and WorkBuddy-specific replay. |
| `b506429e` | 2026-11-22 15:05 | feat(admin): add the prompt request replay interface | Skipped (owner declined, 2026-12-01; frontend of `cd06612d`). |
| `db6f7a2c` | 2026-11-22 17:45 | Fix dropdowns that cannot be scrolled on mobile (all dropdowns) | Adapted (the `APIKeyMultiSelect` part is dropped: that component does not exist in this fork). |
| `586ead54` | 2026-11-22 18:09 | Fix accidental selection on touch scroll, invite account list jumping back and refresh menu overflow | Taken. |
| `083d754b` | 2026-11-22 21:35 | Compute dropdown list scroll distance by the wheel event's delta unit | Taken. |
| `fb03ccd3` | 2026-11-23 10:43 | docs(changelog): v3.2.0 | Skipped (upstream release notes). |
| `83034d59` | 2026-11-23 12:28 | feat(api-keys): add admin weekly reset with rolling cost exemptions | Taken (error messages in English). |
| `0e0c6fa4` | 2026-11-23 16:05 | fix(replay): reconstruct WorkBuddy conversations and user turns | Skipped (owner declined, 2026-12-01; follow-up of `cd06612d`). |
| `244fe6f4` | 2026-11-24 01:15 | feat(admin): add API key exclusions for request recording | Skipped (owner declined, 2026-12-01; follow-up of `cd06612d`). |
| `0894c742` | 2026-11-24 05:42 | Fix OpenAI official price parsing when the model column is wrapped in {"label":...} | Taken. |
| `6a7f092e` | 2026-11-24 05:48 | Upgrade gorilla/websocket to fix govulncheck (GO-2026-6278) | Taken. |
| `667e3e0e` | 2026-11-24 23:09 | fix(accounts): export single account CPA JSON as a top-level object | Taken. |
| `f6c51d7c` | 2026-11-25 11:31 | feat: unify the self-service page account cards and support restricted OAuth re-authorization | Adapted (Codex-only checks, English API errors). |
| `5bc12bea` | 2026-11-25 11:49 | fix(deps): update Gorilla WebSocket for GO-2026-6278 | Taken (same pseudo-version as `6a7f092e`). |
| `28f4a980` | 2026-11-25 12:00 | fix(portal): keep reauthorization cancellable and clipboard focus inside dialogs | Taken. |
| `ce75e1dc` | 2026-11-25 12:13 | fix(usage): retain scoped window accounting when audit rows are filtered | Taken. |
| `f0c8fc19` | 2026-11-25 12:18 | fix(auth): fence concurrent reauthorization and preserve dispatch on reload failure | Taken. |
| `31edb592` | 2026-11-25 12:40 | fix(portal): restart single-use authorization after a failed exchange | Taken. |
| `8ecd1860` | 2026-11-25 18:07 | feat(proxy): forward x-codex-exclude and isolate WS reuse (#922) | Taken. |

### 2026-11-05: upstream `20e4b399..9676bfe8` (v3.1.3 to v3.1.4)

| Upstream commit | Date (UTC) | Subject | Decision |
|---|---|---|---|
| `f22cbf4e` | 2026-11-05 02:30 | fix(images): omit unsupported reasoning effort in image requests | Taken. Fixes "Complexity 'medium' is not supported for this image model." on every image request. |
| `21b28aa4` | 2026-11-05 03:25 | docs(images): document request builder and ingress regression | Taken (code comments and test). |
| `42ffd35d` | 2026-11-04 11:01 | fix(models): account text allowlist no longer hides image models in /v1/models | Taken, adapted to the Codex-only model list, comments translated. |
| `e09111da` | 2026-11-04 05:18 | fix(frontend): detail sheet arrow keys no longer hijack input cursors and dialogs | Taken. |
| `c2a7b55b` | 2026-11-04 05:42 | refactor(frontend): move the sheet key guard into its own module with tests | Taken. |
| `e2efc16c` | 2026-11-04 05:55 | test(frontend): strict editable-element selector, contenteditable=false case | Taken. |
| `fb3e15f0` | 2026-11-04 11:43 | Initial plan | Skipped (empty commit). |
| `9676bfe8` | 2026-11-05 11:29 | docs(changelog): v3.1.4 | Skipped (upstream release notes; this fork has its own changelog). |
