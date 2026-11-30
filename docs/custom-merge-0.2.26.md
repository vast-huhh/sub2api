# Upstream 0.2.26 custom merge

Previous custom commit: `0101721fe2049193d734ce0c05c88361500f1e0b`.
Upstream main: `f53641e53` (277 new commits).
Backup branch: `backup/pre-merge-20261201-0.2.26`.

## Conflict decisions

- Keep DeepSeek search and add upstream Exa across provider construction,
  validation, settings API and UI.
- Adopt raw JSON for web-search URL/sources so unexpected upstream shapes do
  not invalidate terminal events. Custom page reading marshals its URL/sources
  to those fields and retains find-in-page patterns.
- Keep local Responses search emulation after upstream compatibility checks;
  incompatible tool requests use upstream's account failover rather than lossy
  Chat conversion.
- Missing account proxy bindings stay fail-closed and use the proxy-auth cooldown
  class in upstream's new error classification. No direct-network fallback.
- Bedrock tests use upstream model-specific temperature handling and retain
  custom scheduled arithmetic prompts.
- Keep admin-only Turn-State values, length, copy and spreadsheet export;
  add upstream username columns and retain both sets of tests.

The previous custom batch-wallet correction is unchanged: batch deductions
reuse the card wallet, preserving card priority, period quotas, cash fallback,
ledger entries and idempotency. PAT/auth-PAT 401 same-account retry once,
MiniMax prompt auditing and outbound locale remain. No SQL migration changes.

Build on the local host, deploy VPS first and local port 8080 second. Back up
Compose, .env, application data and PostgreSQL dump. Verify data, settings,
history, proxy bindings, node runtimes and migration checksums before/after.
Rollback only the application image; retain the database and all volumes.
