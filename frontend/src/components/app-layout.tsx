import { Link, Outlet, useLocation, useNavigate } from "react-router-dom";
import { AccountMenu, cn, switchAccountUrl } from "@luixtech/ui";
import { UserIcon as UserBoldDuotone } from "@solar-icons/react/bold-duotone";
import { Brand } from "@/components/brand";
import { useAuth } from "@/lib/auth-context";
import { signOut } from "@/lib/sign-out";

export function AppLayout() {
  const { user, config } = useAuth();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const isAccount = /^\/account(\/|$)/.test(pathname);

  return (
    <div className="flex min-h-svh flex-col">
      <header className="sticky top-0 z-30 flex h-[calc(env(safe-area-inset-top,0px)+3.5rem)] items-center justify-between border-b border-border/60 bg-background/95 px-3 pt-[env(safe-area-inset-top,0px)] sm:px-5">
        <Link to="/" className="flex transition-opacity hover:opacity-90">
          <Brand />
        </Link>
        <div className="flex items-center gap-4 sm:gap-6">
          <Link
            to="/"
            aria-current={pathname === "/" ? "page" : undefined}
            className={cn(
              "relative inline-flex h-11 items-center text-[11px] font-black tracking-[0.16em] uppercase transition-colors hover:text-foreground",
              isAccount ? "text-muted-foreground" : "text-foreground",
            )}
          >
            Connections
            {!isAccount && (
              <span className="absolute inset-x-0 bottom-1 h-0.5 rounded-full bg-primary" />
            )}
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
      </header>
      <main className="flex w-full min-w-0 flex-1 flex-col">
        <Outlet />
      </main>
    </div>
  );
}
