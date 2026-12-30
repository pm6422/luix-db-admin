import { Navigate, Route, Routes } from "react-router-dom";
import {
  RouteLoading,
  useSession,
  ServerUnreachable,
  AccountAppearance,
} from "@luixtech/ui";
import { AppLayout } from "@/components/app-layout";
import { accountApi, http, authApi } from "@/lib/api";
import { AuthContext } from "@/lib/auth-context";
import { AccountLayout } from "@/views/account";
import { AccountSettingsView } from "@/views/account/settings-view";
import { HomePage } from "@/views/home-page";
import { LandingPage } from "@/views/landing-page";
import { WorkspacePage } from "@/views/workspace-page";

export function App() {
  const { loading, config, user, refetch, retry } = useSession({
    getConfig: authApi.getConfig,
    getCurrentUser: accountApi.getCurrentUser,
    http,
  });

  if (loading) {
    return <RouteLoading text="Loading Luix DB Admin..." />;
  }
  if (!config || user === undefined) {
    return <ServerUnreachable onRetry={retry} />;
  }
  if (!user) {
    return (
      <LandingPage config={config} onSignedIn={refetch} />
    );
  }
  return (
    <AuthContext.Provider
      value={{ user, config, refetch }}
    >
      <Routes>
        <Route element={<AppLayout />}>
          <Route path="/" element={<HomePage />} />
          <Route path="/c/:key" element={<WorkspacePage />} />
          <Route path="/account" element={<AccountLayout />}>
            <Route index element={<AccountSettingsView />} />
            <Route path="settings" element={<AccountSettingsView />} />
            <Route path="appearance" element={<AccountAppearance themePicker="cards" />} />
          </Route>
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </AuthContext.Provider>
  );
}
