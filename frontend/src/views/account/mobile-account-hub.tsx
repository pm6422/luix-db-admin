import {
  AccountHubSignOut,
  AccountIdentityCard,
  accountSwitcher,
  signOut,
  AccountHubPreferences,
} from "@luixtech/ui";
import { useAuth } from "@/lib/auth-context";

/** The first account page on a phone. */
export function MobileAccountHub() {
  const { user, config } = useAuth();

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
      <AccountHubPreferences />
      <AccountHubSignOut
        onSignOut={signOut}
        onSwitchAccount={accountSwitcher(config.oidcLoginUrl)}
      />
    </div>
  );
}
