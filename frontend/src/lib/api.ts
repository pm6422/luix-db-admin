import axios from "axios";
import type { DisplayPreferencesPayload, DisplayTimeFormat } from "@luixtech/ui";

export const api = axios.create();

export interface AuthConfig {
  mode: "oidc" | "local";
  /** Null in local mode. */
  oidcLoginUrl: string | null;
  /** Where the logo of the identity provider is. */
  oidcOrigin: string | null;
  /** The identity provider assigns the roles, so they cannot be edited here. */
  rolesManaged: boolean;
}

export interface CurrentUser {
  id: string;
  name: string;
  email: string;
  picture: string | null;
  /** Null when times follow the browser. */
  timeZoneId: string | null;
  timeFormatId: DisplayTimeFormat;
  enabled: boolean;
  roleIds: string[];
  isAdmin: boolean;
}

export const authApi = {
  getConfig: () => api.get<AuthConfig>("/api/auth/config").then((r) => r.data),
  login: (body: { username: string; password: string }) =>
    api.post("/api/auth/login", body),
};

export const accountApi = {
  /** Null when nobody is signed in, or somebody who may not use this application. */
  getCurrentUser: () =>
    api
      .get<CurrentUser>("/api/users/me", {
        validateStatus: (status) => [200, 401, 403].includes(status),
      })
      .then((r) => (r.status === 200 ? r.data : null)),
  updatePreferences: (body: DisplayPreferencesPayload) =>
    api.patch("/api/users/me", body),
  getTimeZones: () =>
    api
      .get<Array<{ dictCode: string; dictName: string }>>("/api/time-zones")
      .then((r) => r.data),
};

/** The server's short name for a failure, e.g. IN_USE. */
export const errorCode = (error: unknown) =>
  axios.isAxiosError<{ error?: string }>(error)
    ? error.response?.data?.error
    : undefined;

/** The server's message for a failed request. */
export function errorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError<{ message?: string }>(error)) {
    if (!error.response) return "The server cannot be reached.";
    return error.response.data?.message || fallback;
  }
  return fallback;
}
