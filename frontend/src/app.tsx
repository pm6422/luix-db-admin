import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import axios from "axios";
import { Navigate, Route, Routes } from "react-router-dom";
import { RouteLoading, useSilentSignIn } from "@luixtech/ui";
import { AppLayout } from "@/components/app-layout";
import { ServerUnreachable } from "@/components/server-unreachable";
import { accountApi, api, authApi } from "@/lib/api";
import { AuthContext } from "@/lib/auth-context";
import { AccountLayout } from "@/views/account";
import { Appearance } from "@/views/account/appearance";
import { DisplayPreferences } from "@/views/account/display-preferences";
import { HomePage } from "@/views/home-page";
import { LandingPage } from "@/views/landing-page";
import { WorkspacePage } from "@/views/workspace-page";

export function App() {
  const config = useQuery({
    queryKey: ["auth", "config"],
    queryFn: authApi.getConfig,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const account = useQuery({
    queryKey: ["account", "current"],
    queryFn: accountApi.getCurrentUser,
    // The session may have ended in another tab.
    refetchOnWindowFocus: "always",
  });
  const { data: user, refetch } = account;

  // A 401 means that the session ended; asking for the user again shows the sign-in page.
  useEffect(() => {
    const id = api.interceptors.response.use(undefined, (error: unknown) => {
      if (axios.isAxiosError(error) && error.response?.status === 401) {
        void refetch();
      }
      return Promise.reject(error);
    });
    return () => api.interceptors.response.eject(id);
  }, [refetch]);

  // Uses the account that is signed in to another LuixTech app, without a click on the sign-in button.
  const leaving = useSilentSignIn(
    user === undefined ? undefined : user !== null,
    config.data?.oidcLoginUrl ?? undefined,
  );

  if (config.isPending || account.isPending || leaving) {
    return <RouteLoading text="Loading Luix DB Admin..." />;
  }
  if (!config.data || user === undefined) {
    return (
      <ServerUnreachable
        onRetry={() => {
          void config.refetch();
          void refetch();
        }}
      />
    );
  }
  if (!user) {
    return (
      <LandingPage config={config.data} onSignedIn={() => void refetch()} />
    );
  }
  return (
    <AuthContext.Provider
      value={{ user, config: config.data, refetch: () => void refetch() }}
    >
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="/" element={<HomePage />} />
          <Route path="/c/:key" element={<WorkspacePage />} />
          <Route path="/account" element={<AccountLayout />}>
            <Route index element={<DisplayPreferences />} />
            <Route path="settings" element={<DisplayPreferences />} />
            <Route path="appearance" element={<Appearance />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </AuthContext.Provider>
  );
}
