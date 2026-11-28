import {
  Alert,
  Autocomplete,
  Box,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Stack,
  Switch,
  TextField,
  Typography,
} from "@mui/material";
import { useEffect, useRef, useState } from "react";
import { getDeviceKey, getDeviceName } from "../features/devices/selectors";
import type {
  DeviceRecord,
  DeviceWebhookConfig,
  UpdateDeviceWebhookInput,
} from "../features/devices/types";

const KNOWN_WEBHOOK_EVENTS = [
  "message",
  "message.ack",
  "message.reaction",
  "message.revoked",
  "message.edited",
  "message.deleted",
  "chat_presence",
  "group.participants",
  "group.joined",
  "label.edit",
  "label.association",
  "newsletter.joined",
  "newsletter.left",
  "newsletter.message",
  "newsletter.mute",
  "call.offer",
] as const;

type DeviceWebhookDialogProps = {
  device: DeviceRecord;
  onClose: () => void;
  onLoad: (deviceId: string) => Promise<DeviceWebhookConfig>;
  onSave: (deviceId: string, input: UpdateDeviceWebhookInput) => Promise<DeviceWebhookConfig>;
  onSaved?: (message: string) => void;
};

function splitEvents(raw: string): string[] {
  return raw
    .split(",")
    .map((event) => event.trim())
    .filter(Boolean);
}

function validateWebhookUrl(value: string): string | null {
  if (!value) {
    return null;
  }

  if (!/^https?:\/\//i.test(value)) {
    return "Webhook URL must start with http:// or https://.";
  }

  return null;
}

export function DeviceWebhookDialog({
  device,
  onClose,
  onLoad,
  onSave,
  onSaved,
}: DeviceWebhookDialogProps) {
  const deviceId = getDeviceKey(device);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [webhookUrl, setWebhookUrl] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [eventValues, setEventValues] = useState<string[]>([]);
  const [skipVerify, setSkipVerify] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [confirmClear, setConfirmClear] = useState(false);
  const onLoadRef = useRef(onLoad);

  useEffect(() => {
    onLoadRef.current = onLoad;
  }, [onLoad]);

  useEffect(() => {
    let cancelled = false;

    async function loadConfig() {
      setLoading(true);
      setLoadError(null);
      setSaveError(null);
      setConfirmClear(false);

      try {
        const config = await onLoadRef.current(deviceId);
        if (cancelled) {
          return;
        }

        setWebhookUrl(config.webhookUrl);
        setWebhookSecret(config.webhookSecret);
        setEventValues(splitEvents(config.webhookEvents));
        setSkipVerify(config.webhookInsecureSkipVerify);
        setLoaded(true);
      } catch (err) {
        if (cancelled) {
          return;
        }

        setLoaded(false);
        setLoadError(err instanceof Error ? err.message : "Failed to load webhook settings.");
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }

    void loadConfig();

    return () => {
      cancelled = true;
    };
  }, [deviceId, reloadKey]);

  const urlError = validateWebhookUrl(webhookUrl.trim());
  const usingGlobalWebhook = loaded && webhookUrl.trim() === "";

  async function handleSave(input: UpdateDeviceWebhookInput, message: string) {
    setSaving(true);
    setSaveError(null);

    try {
      await onSave(deviceId, input);
      onSaved?.(message);
      onClose();
    } catch (err) {
      setSaveError(err instanceof Error ? err.message : "Failed to save webhook settings.");
      setConfirmClear(false);
    } finally {
      setSaving(false);
    }
  }

  function handleSubmit() {
    if (urlError) {
      return;
    }

    void handleSave(
      {
        webhookUrl: webhookUrl.trim(),
        webhookSecret,
        webhookEvents: eventValues.join(","),
        webhookInsecureSkipVerify: skipVerify,
      },
      `Webhook for ${deviceId} updated.`,
    );
  }

  function handleUseGlobal() {
    void handleSave(
      {
        webhookUrl: "",
        webhookSecret: "",
        webhookEvents: "",
        webhookInsecureSkipVerify: false,
      },
      `Webhook override removed. ${deviceId} now uses the global webhook.`,
    );
  }

  return (
    <Dialog open onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle sx={{ pb: 1 }}>
        <Stack spacing={0.5}>
          <Typography variant="h5" sx={{ fontWeight: 800 }}>
            Device Webhook
          </Typography>
          <Typography color="text.secondary">
            {getDeviceName(device)} · <code>{deviceId}</code>
          </Typography>
        </Stack>
      </DialogTitle>

      <DialogContent sx={{ pt: 1 }}>
        {loading ? (
          <Box sx={{ minHeight: 240, display: "grid", placeItems: "center" }}>
            <Stack spacing={1.5} sx={{ alignItems: "center" }}>
              <CircularProgress size={28} />
              <Typography color="text.secondary">Loading webhook settings...</Typography>
            </Stack>
          </Box>
        ) : loadError ? (
          <Stack spacing={2} sx={{ pt: 1 }}>
            <Alert severity="error">{loadError}</Alert>
            <Button variant="outlined" onClick={() => setReloadKey((current) => current + 1)}>
              Retry
            </Button>
          </Stack>
        ) : (
          <Stack spacing={2.5} sx={{ pt: 1 }}>
            {usingGlobalWebhook ? (
              <Alert severity="info">
                This device has no webhook override and uses the global webhook. Set a URL below
                to override it.
              </Alert>
            ) : null}

            {saveError ? <Alert severity="error">{saveError}</Alert> : null}

            <TextField
              label="Webhook URL"
              value={webhookUrl}
              onChange={(event) => setWebhookUrl(event.target.value)}
              placeholder="https://your-webhook.com/handler"
              helperText="Leave empty to inherit the global webhook."
              error={Boolean(urlError)}
              fullWidth
            />

            <TextField
              label="Webhook Secret"
              value={webhookSecret}
              onChange={(event) => setWebhookSecret(event.target.value)}
              placeholder="secret-key"
              helperText="Used to sign requests in the X-Hub-Signature-256 header."
              fullWidth
            />

            <Autocomplete<string, true, false, true>
              multiple
              freeSolo
              options={KNOWN_WEBHOOK_EVENTS}
              value={eventValues}
              onChange={(_, next) =>
                setEventValues(
                  next.map((event) => event.trim()).filter(Boolean),
                )
              }
              renderInput={(params) => (
                <TextField
                  {...params}
                  label="Webhook Events"
                  placeholder="message, message.ack"
                  helperText="Empty means the device inherits the global event filter. Type and press Enter to add a custom event."
                />
              )}
            />

            <FormControlLabel
              control={
                <Switch
                  checked={skipVerify}
                  onChange={(event) => setSkipVerify(event.target.checked)}
                />
              }
              label="Allow insecure TLS (skip certificate verification)"
            />

            {!usingGlobalWebhook && !confirmClear ? (
              <Button
                variant="text"
                color="inherit"
                onClick={() => setConfirmClear(true)}
                disabled={saving}
                sx={{ alignSelf: "flex-start" }}
              >
                Remove device override
              </Button>
            ) : null}

            {confirmClear ? (
              <Alert
                severity="warning"
                action={
                  <Stack direction="row" spacing={1}>
                    <Button color="inherit" size="small" onClick={() => setConfirmClear(false)}>
                      Cancel
                    </Button>
                    <Button color="error" size="small" onClick={handleUseGlobal} disabled={saving}>
                      Use global
                    </Button>
                  </Stack>
                }
              >
                Remove this device's webhook override and use the global webhook instead?
              </Alert>
            ) : null}
          </Stack>
        )}
      </DialogContent>

      <DialogActions sx={{ px: 3, pb: 2.5 }}>
        <Button onClick={onClose} disabled={saving}>
          Cancel
        </Button>
        <Button
          variant="contained"
          onClick={handleSubmit}
          disabled={loading || Boolean(loadError) || saving || Boolean(urlError)}
        >
          {saving ? "Saving..." : "Save"}
        </Button>
      </DialogActions>
    </Dialog>
  );
}