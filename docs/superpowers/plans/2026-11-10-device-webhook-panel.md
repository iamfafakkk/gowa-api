# PRD: Device Webhook Panel (React Console)

**Date:** 2026-11-10
**Branch:** new/web-ui
**Status:** Approved for implementation

## Introduction

The Go backend already supports per-device webhook overrides through
`GET`/`PATCH /devices/:device_id/webhook`. The legacy embedded UI only exposes
these fields when a device is created, and the React console (`web/`) exposes
none of them. Operators must currently call the API by hand to inspect or change
a device's webhook. This feature adds a per-device webhook dialog to the React
Devices page so the existing API can be used from the console.

## Goals

- View the current webhook override for any device from the Devices table.
- Create, update, and remove a device-level webhook override.
- Keep global fallback behavior explicit: an empty URL means the device uses the
  global webhook configuration.
- Match the existing React console patterns (MUI, fetch wrappers, auth header,
  English copy).

## User Stories

### US-001: Read a device webhook configuration

**Description:** As an operator, I want to open a webhook dialog from a device
row so I can see whether that device overrides the global webhook.

**Acceptance Criteria:**

- [ ] Every device row has a `Webhook` action next to Login/Logout/Delete.
- [ ] Clicking it opens a dialog that loads `GET /devices/:id/webhook`.
- [ ] The dialog shows URL, secret, events, and skip-verify values.
- [ ] An info state (not an error) is shown when the URL is empty, explaining the
      device uses the global webhook.
- [ ] A load failure shows an error alert with a retry action.

### US-002: Update a device webhook configuration

**Description:** As an operator, I want to edit and save a webhook override so I
can route that device's events to a different endpoint.

**Acceptance Criteria:**

- [ ] URL, secret, events, and skip-verify are editable.
- [ ] Events use a multi-select with common WhatsApp events plus free-text entry.
- [ ] Saving sends `PATCH /devices/:id/webhook` with all four fields.
- [ ] A URL that is non-empty but not `http(s)://` is rejected before saving.
- [ ] Successful save closes the dialog and shows a success message on the page.
- [ ] Save failure keeps the dialog open and shows an error alert.

### US-003: Remove a device override

**Description:** As an operator, I want to clear a device override so it falls
back to the global webhook.

**Acceptance Criteria:**

- [ ] When the loaded URL is non-empty, the dialog offers a `Use global instead`
      action.
- [ ] Confirming it sends an empty `webhook_url` (plus empty secret/events and
      skip-verify off), which the backend stores as no override.
- [ ] The dialog closes and the page shows a success message.

## Functional Requirements

- FR-1: Add `DeviceWebhookConfig` and `UpdateDeviceWebhookInput` types in
  `web/src/features/devices/types.ts` (camelCase, UI-facing).
- FR-2: Add `getDeviceWebhook(deviceId)` and `updateDeviceWebhook(deviceId, input)`
  to `web/src/features/devices/api.ts`, mapping snake_case API fields.
- FR-3: Expose both calls through `DevicesContext`/`DevicesProvider` so pages
  stay on the existing pattern.
- FR-4: Add `DeviceWebhookDialog` under `web/src/components/` with props:
  device, onClose, onLoad, onSave, onSaved.
- FR-5: Render the dialog from `DevicesPage` with a row-level `Webhook` button.
- FR-6: Known event options: `message`, `message.ack`, `message.reaction`,
  `message.revoked`, `message.edited`, `message.deleted`, `chat_presence`,
  `group.participants`, `group.joined`, `label.edit`, `label.association`,
  `newsletter.joined`, `newsletter.left`, `newsletter.message`,
  `newsletter.mute`, `call.offer`.
- FR-7: The events value is stored as a comma-separated string, matching the API.

## Non-Goals

- No webhook configuration during device creation in the React console.
- No webhook delivery history, retry queue UI, or signature tester.
- No backend or legacy Vue UI changes.
- No global webhook settings page.

## Design Considerations

- Reuse the existing dialog patterns from `DeviceLoginDialog`.
- Keep copy in English to match the current console.
- Inputs use example placeholders.
- Show secret as a normal text field (same behavior as the legacy UI).

## Technical Considerations

- `PATCH` requires the `webhook_url` key to be present; the form always sends it.
- Sending an empty `webhook_url` clears the override in SQLite, and the backend
  falls back to `WHATSAPP_WEBHOOK`.
- Per-device `webhook_events` replaces the global whitelist; empty means inherit.
- Fetch calls must include the JWT via `withAuthHeader`.

## Success Metrics

- An operator can inspect and change a device webhook in under 30 seconds without
  using curl.
- No regressions in the Devices table actions or login dialog.

## Open Questions

None.