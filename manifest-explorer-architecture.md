# Manifest Explorer Architecture

## Why This Exists

The previous frontend treated manifests as a single predetermined screen backed by `GET /api/v1/manifests/current`.

That was narrower than the actual backend model. AutoLab working-memory manifests exist at three scopes:

- `global`
- `thread`
- `proposal`

The UI now treats manifests as an operator surface with two layers:

- `Manifest Explorer`: choose which scoped memory snapshot to inspect
- `Manifest Detail`: read one specific manifest in the narrative viewer

## Current Route Model

Frontend routes:

- `/manifests`
- `/manifests/$manifestId`
- `/manifest` -> redirect to `/manifests`

The old singular route is preserved only as a compatibility redirect.

## API Surface

Existing manifest APIs:

- `GET /api/v1/manifests/current`
  Returns the latest published global manifest.
- `GET /api/v1/manifests/{id}`
  Returns a manifest by id.
- `GET /api/v1/threads/{id}/manifest`
  Returns the latest published thread-scoped manifest.
- `GET /api/v1/proposals/{id}/manifest`
  Returns the latest published proposal-scoped manifest.

New explorer API:

- `GET /api/v1/manifests`

Supported query params:

- `scope=global|thread|proposal`
- `thread_id=<uuid>`
- `proposal_id=<uuid>`
- `limit=<n>`
- `cursor=<opaque>`
- `latest_only=true|false`

Default behavior:

- `latest_only=true`
- cursor ordering is `created_at DESC, id DESC`

## Manifest Explorer Data Model

`GET /api/v1/manifests` returns a paginated manifest inventory with the metadata needed for the explorer:

- manifest identity and scope
- version and status
- summary
- created timestamp
- thread id / thread title / thread slug
- proposal id / proposal title
- `source_ref_count`
- `status_snapshot`

The explorer uses:

- `GET /api/v1/control-plane/overview` for the KPI strip
- `GET /api/v1/manifests/current` for the featured global card
- `GET /api/v1/manifests?scope=thread&latest_only=true`
- `GET /api/v1/manifests?scope=proposal&latest_only=true`

## Detail Model

`/manifests/$manifestId` is the canonical reader for a single manifest.

It uses:

- `GET /api/v1/manifests/{id}`

The detail screen is intentionally narrative and scope-agnostic. A global, thread, or proposal manifest is rendered through the same reader.

## Relationship To Other Screens

Thread and proposal detail pages should deep-link to the canonical manifest detail route whenever `current_manifest_id` is present.

That means:

- thread pages expose the current thread memory snapshot
- proposal pages expose the current proposal memory snapshot
- the explorer remains the best entry point for browsing manifests as a system

## Backend Notes

The list endpoint is read-only and does not change manifest storage semantics.

Versioning is still per scope target:

- global versions are global-only
- thread versions are unique per thread
- proposal versions are unique per proposal

Thread and proposal manifests continue to update `current_manifest_id` on their parent rows when published.

## Follow-On Opportunities

- Add first-class frontend routes for `/threads/$threadId/manifest` and `/proposals/$proposalId/manifest` that resolve and render the canonical detail view.
- Add richer manifest filtering in the explorer, such as `updated recently`, `has escalations`, or `approved proposals only`.
- Add manifest history mode in the explorer using `latest_only=false`.
- Add explicit links from explorer rows to the owning thread or proposal detail screens.
