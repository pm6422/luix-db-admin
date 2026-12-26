import axios from "axios";

export const api = axios.create();

export interface AuthConfig {
  mode: "local" | "oidc";
  oidcLoginUrl?: string | null;
  oidcOrigin?: string | null;
}

export type TimeFormat = "24H" | "12H" | "ISO";

export interface CurrentUser {
  id: string;
  username: string;
  email: string;
  name: string;
  picture?: string | null;
  timeZoneId?: string | null;
  timeFormatId: TimeFormat;
  isAuthenticated: boolean;
  isAdmin: boolean;
}

export const authApi = {
  config: () =>
    api.get<AuthConfig>("/open-api/auth/config").then((r) => r.data),
  login: (body: { username: string; password: string }) =>
    api.post("/open-api/auth/login", body),
};

export const accountApi = {
  currentUser: () =>
    api.get<CurrentUser | null>("/open-api/accounts/user").then((r) => r.data),
  updatePreferences: (body: {
    timeZoneId: string | null;
    timeFormatId: string;
  }) => api.put("/api/accounts/user", body),
  timeZones: () =>
    api
      .get<
        Array<{ dictCode: string; dictName: string }>
      >("/api/accounts/all-supported-time-zones")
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
