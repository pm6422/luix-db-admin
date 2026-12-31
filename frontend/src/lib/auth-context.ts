import { createContext, useContext } from "react";
import type { AuthConfig, CurrentUser } from "@luixtech/ui";

export interface AuthContextValue {
  user: CurrentUser;
  config: AuthConfig;
  refetch: () => void;
}

export const AuthContext = createContext<AuthContextValue | null>(null);

/** The signed-in user. Only for pages shown after sign-in. */
export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuth needs a signed-in user");
  return value;
}
