import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, matchPath } from "react-router-dom";
import {
  Button,
  DisplayPreferencesForm,
  LuixTechFooter,
  Separator,
  ThemeAppearancePicker,
} from "@luixtech/ui";
import { ArrowLeftIcon as ArrowLeftLinear } from "@solar-icons/react/linear";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";
import { connectionsQuery } from "@/lib/databases";
import { readLastPlace } from "@/lib/last-place";

export function AccountPage() {
  const { user, config, refresh } = useAuth();
  const [providerIconFailed, setProviderIconFailed] = useState(false);
  const { data: timeZones = [] } = useQuery({
    queryKey: ["account", "time-zones"],
    queryFn: accountApi.timeZones,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const providerIconUrl =
    config.mode === "oidc" && config.oidcOrigin
      ? `${config.oidcOrigin}/assets/images/logos/logo-with-text.svg`
      : null;
  const showProviderLogo = Boolean(providerIconUrl && !providerIconFailed);

  return (
    <div className="flex flex-1 flex-col">
      <div className="w-full flex-1 space-y-6 px-3 py-4 sm:px-5 md:py-8">
        <div className="space-y-3">
          <BackLink />
          <h1 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">
            Account Settings
          </h1>
        </div>
        <DisplayPreferencesForm
          user={{ ...user, roleLabel: "ADMIN" }}
          authProviderLabel={
            config.mode === "local"
              ? "Local account"
              : showProviderLogo
                ? " "
                : "Luix Passport"
          }
          authProviderIcon={
            showProviderLogo && providerIconUrl ? (
              <div className="flex flex-col items-end gap-1">
                <span className="text-[10px] font-semibold tracking-wider text-muted-foreground/70 uppercase leading-none">
                  Signed in with
                </span>
                <img
                  src={providerIconUrl}
                  alt="Luix Passport"
                  title="Signed in with Luix Passport"
                  draggable={false}
                  referrerPolicy="no-referrer"
                  onError={() => setProviderIconFailed(true)}
                  className="h-6 w-auto shrink-0 select-none"
                />
              </div>
            ) : undefined
          }
          timezones={timeZones}
          onSave={async (values) => {
            await accountApi.updatePreferences(values);
            refresh();
          }}
        />
        <Separator />
        <ThemeAppearancePicker description="Applies to this browser." />
      </div>
      <LuixTechFooter appName="Luix DB Admin" />
    </div>
  );
}

/** Leads back to where the user was, with the same tab open. */
function BackLink() {
  const { data: connections } = useQuery(connectionsQuery);
  const place = readLastPlace();
  // The address contains the key encoded, or as typed by the user.
  const key = matchPath("/c/:key", place.split("?")[0])?.params.key;
  const connection = connections?.find(
    (c) => c.key === key || encodeURIComponent(c.key) === key,
  );

  return (
    <Button
      asChild
      variant="ghost"
      size="sm"
      className="-ml-2 max-w-full text-muted-foreground"
    >
      <Link to={connection ? place : "/"}>
        <ArrowLeftLinear size={16} />
        <span className="truncate">
          Back to {connection ? connection.name : "Connections"}
        </span>
      </Link>
    </Button>
  );
}
