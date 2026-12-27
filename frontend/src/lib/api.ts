import axios from "axios";
import type { DisplayPreferencesPayload, DisplayTimeFormat } from "@luixtech/ui";

export const http = axios.create({
  baseURL: "/api",
  withCredentials: true,
});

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
  getConfig: () => http.get<AuthConfig>("/auth/config").then((r) => r.data),
  login: (body: { username: string; password: string }) =>
    http.post("/auth/login", body),
};

export const accountApi = {
  /** Null when nobody is signed in, or somebody who may not use this application. */
  getCurrentUser: () =>
    http
      .get<CurrentUser>("/users/me", {
        validateStatus: (status) => [200, 401, 403].includes(status),
      })
      .then((r) => (r.status === 200 ? r.data : null)),
  updatePreferences: (body: DisplayPreferencesPayload) =>
    http.patch("/users/me", body),
  getTimeZones: () =>
    http
      .get<Array<{ dictCode: string; dictName: string }>>("/time-zones")
      .then((r) => r.data),
};

/** The server's short name for a failure, e.g. IN_USE. */
export const errorCode = (error: unknown) =>
  axios.isAxiosError<{ error?: string }>(error)
    ? error.response?.data?.error
    : undefined;
