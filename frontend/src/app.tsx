import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import axios from "axios";
import { Navigate, Route, Routes } from "react-router-dom";
import { Button, RouteLoading } from "@luixtech/ui";
import { AppLayout } from "@/components/app-layout";
import { accountApi, api, authApi } from "@/lib/api";
import { AuthContext } from "@/lib/auth-context";
import { AccountLayout } from "@/views/account/account-layout";
import {
  AboutView,
  AppearanceView,
  PreferencesView,
} from "@/views/account/views";
import { HomePage } from "@/views/home-page";
import { SignInPage } from "@/views/sign-in-page";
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

  if (config.isPending || account.isPending) {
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
    return <SignInPage config={config.data} onSignedIn={refresh} />;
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
            <Route index element={<PreferencesView />} />
            <Route path="settings" element={<PreferencesView />} />
            <Route path="appearance" element={<AppearanceView />} />
            <Route path="about" element={<AboutView />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </AuthContext.Provider>
  );
}
