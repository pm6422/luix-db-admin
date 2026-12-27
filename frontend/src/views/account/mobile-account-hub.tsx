import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  AccountHubSignOut,
  AccountIdentityCard,
  switchAccountUrl,
} from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { useAuth } from "@/lib/auth-context";
import { signOut } from "@/lib/sign-out";

/** The first account page on a phone. */
export function MobileAccountHub() {
  const { user, config } = useAuth();
  const navigate = useNavigate();

  return (
    <div className="w-full space-y-4 font-sans pt-1">
      <AccountIdentityCard
        name={user.name}
        email={user.email}
        picture={user.picture}
        isAdmin
        roleLabel="ADMIN"
        authMode={config.mode}
        oidcOrigin={config.oidcOrigin}
      />
      <AccountHubGroup title="Settings & Preferences">
        <AccountHubRow
          title="Display Preferences"
          description="Time zone & time format"
          icon={<SettingsBoldDuotone size={18} />}
          onClick={() => navigate("/account/settings")}
        />
        <AccountHubRow
          title="Appearance"
          description="Dark / light / system mode"
          icon={<PaletteBoldDuotone size={18} />}
          onClick={() => navigate("/account/appearance")}
        />
      </AccountHubGroup>
      <AccountHubSignOut
        onSignOut={signOut}
        onSwitchAccount={
          config.oidcLoginUrl
            ? () =>
                window.location.assign(
                  switchAccountUrl(config.oidcLoginUrl ?? ""),
                )
            : undefined
        }
      />
    </div>
  );
}
