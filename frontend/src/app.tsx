import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import axios from "axios";
import { Navigate, Route, Routes } from "react-router-dom";
import { Button, RouteLoading, useSilentSignIn } from "@luixtech/ui";
import { AppLayout } from "@/components/app-layout";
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
    queryFn: authApi.config,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const account = useQuery({
    queryKey: ["account", "current"],
    queryFn: accountApi.currentUser,
    // The session may have ended in another tab.
    refetchOnWindowFocus: "always",
  });
  const { refetch } = account;

  // A 401 means that the session ended; asking for the user again shows the sign-in page.
  useEffect(() => {
    const id = api.interceptors.response.use(undefined, (error: unknown) => {
      if (
        axios.isAxiosError(error) &&
        error.response?.status === 401 &&
        error.config?.url?.startsWith("/api/")
      ) {
        void refetch();
      }
      return Promise.reject(error);
    });
    return () => api.interceptors.response.eject(id);
  }, [refetch]);

  // Uses the account that is signed in to another LuixTech app, without a click on the sign-in button.
  // The server answers null when nobody is signed in; undefined means that it did not answer.
  const leaving = useSilentSignIn(
    account.data === null ? false : account.data?.isAuthenticated,
    config.data?.mode === "oidc"
      ? (config.data.oidcLoginUrl ?? undefined)
      : undefined,
  );

  if (config.isPending || account.isPending || leaving) {
    return <RouteLoading text="Loading Luix DB Admin..." />;
  }
  if (!config.data || account.data === undefined) {
    return (
      <div className="flex min-h-svh flex-col items-center justify-center gap-4 p-6 text-center">
        <p className="text-sm text-muted-foreground">
          The server cannot be reached.
        </p>
        <Button
          variant="outline"
          onClick={() => {
            void config.refetch();
            void refetch();
          }}
        >
          Try again
        </Button>
      </div>
    );
  }

  const refresh = () => void refetch();
  if (!account.data?.isAuthenticated) {
    return <LandingPage config={config.data} onSignedIn={refresh} />;
  }
  return (
    <AuthContext.Provider
      value={{ user: account.data, config: config.data, refresh }}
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
