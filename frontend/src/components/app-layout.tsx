import { Link, Outlet, useNavigate } from "react-router-dom";
import { AccountMenu } from "@luixtech/ui";
import { UserIcon as UserBoldDuotone } from "@solar-icons/react/bold-duotone";
import { Brand } from "@/components/brand";
import { useAuth } from "@/lib/auth-context";

/** Signs out with a form, because the identity provider may answer with a redirect to its own page. */
function signOut() {
  const form = document.createElement("form");
  form.method = "POST";
  form.action = "/open-api/auth/logout";
  document.body.appendChild(form);
  form.submit();
}

export function AppLayout() {
  const { user } = useAuth();
  const navigate = useNavigate();

  return (
    <div className="flex min-h-svh flex-col">
      <header className="sticky top-0 z-30 flex h-[calc(env(safe-area-inset-top,0px)+3.5rem)] items-center justify-between border-b border-border/60 bg-background/95 px-3 pt-[env(safe-area-inset-top,0px)] sm:px-5">
        <Link to="/" className="flex transition-opacity hover:opacity-90">
          <Brand />
        </Link>
        <AccountMenu
          user={{ name: user.name, email: user.email, picture: user.picture }}
          items={[
            {
              label: "Account Settings",
              icon: <UserBoldDuotone size={16} />,
              onSelect: () => navigate("/account"),
            },
          ]}
          onSignOut={signOut}
        />
      </header>
      <main className="flex w-full min-w-0 flex-1 flex-col">
        <Outlet />
      </main>
    </div>
  );
}
