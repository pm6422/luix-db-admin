import { useQuery } from "@tanstack/react-query";
import { DisplayPreferencesForm } from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { AccountSection } from "./section";

export function DisplayPreferences() {
  const { user, config, refresh } = useAuth();
  const { data: timeZones = [] } = useQuery({
    queryKey: ["account", "time-zones"],
    queryFn: accountApi.timeZones,
    staleTime: Number.POSITIVE_INFINITY,
  });

  return (
    <AccountSection
      title="Display Preferences"
      description="Set your preferred time zone and time format."
    >
      <DisplayPreferencesForm
        authMode={config.mode}
        oidcOrigin={config.oidcOrigin}
        user={{ ...user, isAdmin: true, roleLabel: "ADMIN" }}
        timezones={timeZones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refresh();
        }}
      />
    </AccountSection>
  );
}
