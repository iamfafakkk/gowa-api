import { createContext } from "react";
import type {
  CreateDeviceInput,
  DeviceRecord,
  DeviceWebhookConfig,
  LoginCodeInput,
  LoginCodeResult,
  LoginQrResult,
  UpdateDeviceWebhookInput,
} from "./types";

export type DevicesContextValue = {
  devices: DeviceRecord[];
  loading: boolean;
  refreshing: boolean;
  error: string | null;
  refreshDevices: () => Promise<void>;
  createDevice: (input: CreateDeviceInput) => Promise<DeviceRecord>;
  requestQrLogin: (deviceId: string) => Promise<LoginQrResult>;
  requestCodeLogin: (input: LoginCodeInput) => Promise<LoginCodeResult>;
  logoutDevice: (deviceId: string) => Promise<void>;
  deleteDevice: (deviceId: string) => Promise<void>;
  getDeviceWebhook: (deviceId: string) => Promise<DeviceWebhookConfig>;
  updateDeviceWebhook: (
    deviceId: string,
    input: UpdateDeviceWebhookInput,
  ) => Promise<DeviceWebhookConfig>;
};

export const DevicesContext = createContext<DevicesContextValue | null>(null);
