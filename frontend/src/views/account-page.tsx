import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import {
  DisplayPreferencesForm,
  PageHeader,
  ThemeAppearancePicker,
} from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountPage() {
  const { user, config, refresh } = useAuth();
  const navigate = useNavigate();
  const { data: timeZones = [] } = useQuery({
    queryKey: ["account", "time-zones"],
    queryFn: accountApi.timeZones,
    staleTime: Number.POSITIVE_INFINITY,
  });

  return (
    <div className="mx-auto w-full max-w-3xl space-y-8 px-3 py-5 sm:px-5">
      <PageHeader
        title="Account Settings"
        onBack={() => navigate("/")}
        showSeparator
      />
      <DisplayPreferencesForm
        user={{ ...user, roleLabel: "ADMIN" }}
        authProviderLabel={
          config.mode === "local" ? "Local account" : "Single sign-on"
        }
        timezones={timeZones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refresh();
        }}
      />
      <ThemeAppearancePicker />
      <section className="space-y-2 text-sm text-muted-foreground">
        <h2 className="font-semibold text-foreground">About</h2>
        <p>
          <External href="https://github.com/pm6422/luix-db-admin">
            Luix DB Admin
          </External>{" "}
          is open source under the Apache License 2.0.
        </p>
        <p>
          Icons:{" "}
          <External href="https://www.figma.com/community/file/1166831539721848736">
            Solar Icons
          </External>{" "}
          by 480 Design,{" "}
          <External href="https://creativecommons.org/licenses/by/4.0/">
            CC BY 4.0
          </External>
          .
        </p>
      </section>
    </div>
  );
}

function External({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="underline underline-offset-4 hover:text-foreground"
    >
      {children}
    </a>
  );
}
