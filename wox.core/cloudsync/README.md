# Cloud Sync record compatibility

The client chooses a record format **only when creating a new data encryption key**. Existing datasets keep their original format. Never flip the format of a cached key in place.

| Format | Plaintext inside the encrypted key envelope | Record authentication |
| --- | --- | --- |
| Legacy | 32-byte DEK | Original AAD for upserts. Timestamps and deletes depend on the service. |
| Authenticated (2) | Byte 0x02 followed by the 32-byte DEK | AES-GCM covers the operation, identity and client timestamp. A delete carries an encrypted empty value. |

## Service rollout

Clients advertise `X-Wox-Sync-Protocol: 2`. An absent `supports_authenticated_records` on `/v1/sync/key/status` defaults to false for old Workers. New Workers require migration 0012 before deployment. New authenticated datasets require explicit `record_format: 2` at initialization. Old clients can keep using existing legacy datasets. They receive `sync_upgrade_required` for authenticated datasets.

The Worker assigns a new key version to each authenticated dataset. On `sync_key_changed`, the client stops background synchronization until unlock. Replacing a cached key clears the old cursor, encrypted retries and version baselines while preserving pending local edits.

Run `WOX_CORE_DIR=/absolute/path/to/Wox/wox.core npm test -- test/sync_interop.test.ts` in the wox-sync repository for the cross-version Miniflare test.

The client reads the format from the authenticated envelope on unlock. It never retries failed authentication with the legacy format. Local per-record timestamps prevent rollback to previously observed versions. A fresh device has no trusted high-water mark. Detecting omitted records or a stale initial snapshot requires an independent freshness mechanism.

## Local recovery

A failed apply keeps the encrypted wire record in SQLite before advancing the cursor. Retry runs on subsequent pulls and rechecks authentication, exclusions and local versions. A failure to authenticate a page or persist its retry data leaves the cursor unchanged.

New conflict archives use the originating sync key and a separate AAD domain. `DecodeConflictArchive` accepts both these files and historical plaintext JSON. Key resets can make encrypted archives unreadable. An account switch retires queued uploads and clears retry rows, sync history and version baselines. User settings and archived files remain on the device.
