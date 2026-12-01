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
| Upstream commit | `8ecd1860ddfe3f29edbc2cb1fc7d23cd56b40630` ("feat(proxy): forward x-codex-exclude and isolate WS reuse (#922)") |
| Upstream commit date | 2026-11-25 18:07 UTC |
| Reviewed on | 2026-11-26 |
| Fork point (first fork commit's upstream base) | `20e4b399` (upstream v3.1.3, 2026-11-04) |

## History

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
