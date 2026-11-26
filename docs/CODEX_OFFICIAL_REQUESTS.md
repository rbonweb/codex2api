# Codex official request format compatibility

This feature targets the HTTP, native WebSocket and compaction v2 request formats of Codex CLI `rust-v0.160.0`. It provides optional per-account device identifier pinning and request field preservation. The implementation lives in the Go sources, so the existing Dockerfile or release workflow builds it as usual.

All three environment variables are optional. When unset, the existing behavior is kept; restart the application after changing them. The variables are used inside the gateway only and are never sent upstream as extra fields.

## Pin the installation ID per account

Turn on account fingerprint mode in the admin console; `single_machine_multi_window` is recommended. Then configure the IDs in `.env` by the account's database ID:

```dotenv
CODEX_ACCOUNT_INSTALLATION_IDS={"1":"11111111-1111-4111-8111-111111111111","2":"11111111-1111-4111-8111-111111111111","3":"22222222-2222-4222-8222-222222222222"}
```

The UUIDs in the example are for testing only. For a real deployment, generate your own with `python -c "import uuid; print(uuid.uuid4())"` and keep the configuration persistent.

- The key is the database ID of the gateway account record, not the email or the upstream workspace ID.
- Several workspace records of the same upstream account may share one UUID; different accounts use different UUIDs.
- An explicit setting wins over the older per-account custom installation ID header and the automatically derived value. A change of the downstream installation ID does not change the configured value.
- The UUID must be a lowercase, hyphenated, standard UUIDv4. A wrong setting is rejected at startup, and the error message does not print the configured content.
- With fingerprint mode `off`, the account identity inside the request body is not rewritten. Accounts without a setting keep the existing identity rules.
- Sessions and threads stay isolated by the existing rules; pinning a device does not merge conversations of different users.
- An installation ID already present in `client_metadata` is rewritten. Requests without such metadata do not gain these fields.

For an account with a configured installation ID, the final outbound assembly removes the standalone `X-Codex-Installation-Id` request header. The installation ID lives in the request body metadata. The JSON projection in the `x-codex-turn-metadata` header keeps the installation ID but leaves out the large `tool_namespaces_info`, which stays in the request body. The WebSocket turn state stays in each `response.create` frame and is not put into the handshake headers.

## Turn off the generated attestation

```dotenv
CODEX_DISABLE_GENERATED_ATTESTATION=true
```

When enabled, the unified attestation assembly does not send `X-OAI-Attestation`, including a value in a frozen snapshot. The switch is off by default, which keeps the existing attestation policy.

## Preserve official-format request fields

```dotenv
CODEX_PRESERVE_OFFICIAL_REQUEST_FIELDS=true
```

This takes effect only when a Responses request carries all of the following metadata:

1. `client_metadata.x-codex-installation-id` is not empty.
2. `client_metadata.x-codex-turn-metadata` is the string form of a JSON object.
3. The embedded object's `installation_id` equals the installation ID above, and `session_id`, `thread_id` and `request_kind` are all not empty.

This recognizes the request format only; it does not authenticate where the client came from. Downstream callers still need normal authentication.

When it takes effect, `input[].id` and `input[].internal_chat_message_metadata_passthrough` are kept. HTTP `/responses` and WebSocket frames do not fill in a missing `instructions`, and they do not inject the default image tool and its bridge prompt. Existing instructions and explicit tools are still processed as usual. Account identity mapping, cache isolation, tool pairing and the other format repairs still apply.

Compaction v2 goes through `/responses` and is covered too. The older `/responses/compact` endpoint still fills in instructions as before. Ordinary requests, or requests with the switch off, keep the existing field cleanup and compatibility defaults.

HTTP zstd is the existing `codex_request_compression` admin setting and is independent of these environment variables.

## Build from source and verify

```sh
docker build --build-arg BUILD_VERSION=dev-official-wire -t codex2api:dev-official-wire .
```

You can also build the frontend as described in the contributing guide and then run `go build .`, or deploy from source with `docker-compose.local.yml`. The repository's Docker and release workflows build from source as well, so no binary needs to be swapped into an official prebuilt image.

Targeted regression command:

```sh
go test ./proxy ./proxy/wsrelay -run 'TestOfficialFields|TestOfficialWire' -count=1
```

The tests cover the switch on and off, compatibility with no configuration, missing session metadata, several accounts and workspaces, HTTP compression, header projection, and consistency between WebSocket frames and the frozen handshake. All tests use mock tokens, local upstreams and made-up UUIDs.

This compatibility covers request headers and request bodies only; the TLS handshake, HTTP/2 settings and WebSocket compression negotiation do not become identical to the official client because of it.
