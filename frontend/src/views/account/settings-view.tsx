import { useNavigate } from "react-router-dom";
import {
  DisplayPreferencesForm,
  SideNavSection,
  useTimeZones,
} from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountSettingsView() {
  const { user, config, refetch } = useAuth();
  const navigate = useNavigate();
  const { data: timeZones = [] } = useTimeZones(accountApi);

  return (
    <SideNavSection
      title="Display Preferences"
      description="Set your preferred time zone and time format."
      onBack={() => navigate("/account")}
    >
      <DisplayPreferencesForm
        authMode={config.mode}
        oidcOrigin={config.oidcOrigin}
        user={{ ...user, isAdmin: true, roleLabel: "ADMIN" }}
        timeZones={timeZones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refetch();
        }}
      />
    </SideNavSection>
  );
}
