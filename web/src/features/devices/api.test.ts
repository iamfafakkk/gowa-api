import { afterEach, describe, expect, test, vi } from "vitest";
import { getDeviceWebhook, updateDeviceWebhook } from "./api";

function jsonResponse(payload: unknown) {
  return {
    ok: true,
    json: async () => payload,
  };
}

describe("device webhook api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("getDeviceWebhook maps the API payload to camelCase", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        message: "Device webhook retrieved",
        results: {
          device_id: "device alpha",
          webhook_url: "https://hook.example.com",
          webhook_secret: "s3cret",
          webhook_events: "message,message.ack",
          webhook_insecure_skip_verify: true,
        },
      }),
    );

    vi.stubGlobal("fetch", fetchMock);

    const result = await getDeviceWebhook("device alpha");

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/devices/device%20alpha/webhook");
    expect(init.headers).toBeInstanceOf(Headers);
    expect(result).toEqual({
      webhookUrl: "https://hook.example.com",
      webhookSecret: "s3cret",
      webhookEvents: "message,message.ack",
      webhookInsecureSkipVerify: true,
    });
  });

  test("getDeviceWebhook treats missing fields as an empty override", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        results: {
          device_id: "device-alpha",
          webhook_url: "",
        },
      }),
    );

    vi.stubGlobal("fetch", fetchMock);

    const result = await getDeviceWebhook("device-alpha");

    expect(result).toEqual({
      webhookUrl: "",
      webhookSecret: "",
      webhookEvents: "",
      webhookInsecureSkipVerify: false,
    });
  });

  test("updateDeviceWebhook sends a PATCH with snake_case fields", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        results: {
          device_id: "device-alpha",
          webhook_url: "https://hook.example.com",
          webhook_secret: "s3cret",
          webhook_events: "message,message.ack",
          webhook_insecure_skip_verify: false,
        },
      }),
    );

    vi.stubGlobal("fetch", fetchMock);

    const result = await updateDeviceWebhook("device alpha", {
      webhookUrl: " https://hook.example.com ",
      webhookSecret: "s3cret",
      webhookEvents: "message,message.ack",
      webhookInsecureSkipVerify: false,
    });

    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/devices/device%20alpha/webhook");
    expect(init.method).toBe("PATCH");
    expect((init.headers as Headers).get("Content-Type")).toBe("application/json");
    expect(init.body).toBe(
      JSON.stringify({
        webhook_url: "https://hook.example.com",
        webhook_secret: "s3cret",
        webhook_events: "message,message.ack",
        webhook_insecure_skip_verify: false,
      }),
    );
    expect(result.webhookUrl).toBe("https://hook.example.com");
  });

  test("updateDeviceWebhook accepts an empty URL to clear the override", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      jsonResponse({
        results: {
          device_id: "device-alpha",
          webhook_url: "",
          webhook_secret: "",
          webhook_events: "",
          webhook_insecure_skip_verify: false,
        },
      }),
    );

    vi.stubGlobal("fetch", fetchMock);

    await updateDeviceWebhook("device-alpha", {
      webhookUrl: "",
      webhookSecret: "",
      webhookEvents: "",
      webhookInsecureSkipVerify: false,
    });

    const [, init] = fetchMock.mock.calls[0];
    expect(init.body).toBe(
      JSON.stringify({
        webhook_url: "",
        webhook_secret: "",
        webhook_events: "",
        webhook_insecure_skip_verify: false,
      }),
    );
  });
});