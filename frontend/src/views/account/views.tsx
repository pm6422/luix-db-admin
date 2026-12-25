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

interface SectionProps {
  title: string;
  description: string;
  children: ReactNode;
}

function Section({ title, description, children }: SectionProps) {
  const navigate = useNavigate();
  return (
    <div className="space-y-6">
      <PageHeader
        title={title}
        description={description}
        onBack={() => navigate("/account")}
        backMobileOnly
        showSeparator
      />
      {children}
    </div>
  );
}

export function PreferencesView() {
  const { user, config, refresh } = useAuth();
  const { data: timeZones = [] } = useQuery({
    queryKey: ["account", "time-zones"],
    queryFn: accountApi.timeZones,
    staleTime: Number.POSITIVE_INFINITY,
  });
  return (
    <Section
      title="Display Preferences"
      description="Set your preferred time zone and time format."
    >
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
    </Section>
  );
}

export function AppearanceView() {
  return (
    <Section
      title="Appearance"
      description="Customize the appearance of the application."
    >
      <ThemeAppearancePicker description="Applies to this browser." />
    </Section>
  );
}

export function AboutView() {
  return (
    <Section
      title="About"
      description="A web tool for PostgreSQL, MySQL and SQLite."
    >
      <dl className="divide-y divide-border/40 rounded-2xl border border-border/40 bg-card/80 text-sm">
        <Fact name="Source code">
          <External href="https://github.com/pm6422/luix-db-admin">
            pm6422/luix-db-admin
          </External>
        </Fact>
        <Fact name="License">
          <External href="https://www.apache.org/licenses/LICENSE-2.0">
            Apache License 2.0
          </External>
        </Fact>
        <Fact name="Icons">
          <External href="https://www.figma.com/community/file/1166831539721848736">
            Solar Icons
          </External>{" "}
          by 480 Design,{" "}
          <External href="https://creativecommons.org/licenses/by/4.0/">
            CC BY 4.0
          </External>
        </Fact>
      </dl>
    </Section>
  );
}

function Fact({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-5 py-3.5">
      <dt className="text-muted-foreground">{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}

function External({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className="underline underline-offset-4 hover:text-muted-foreground"
    >
      {children}
    </a>
  );
}
