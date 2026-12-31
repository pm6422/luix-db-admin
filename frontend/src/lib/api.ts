import axios from "axios";
import { createAccountApi } from "@luixtech/ui";

export const http = axios.create({
  baseURL: "/api",
  withCredentials: true,
});

export const accountApi = createAccountApi(http);

/** The server's short name for a failure, e.g. IN_USE. */
export const errorCode = (error: unknown) =>
  axios.isAxiosError<{ error?: string }>(error)
    ? error.response?.data?.error
    : undefined;
