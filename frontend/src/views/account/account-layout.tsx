import { Link, Outlet, useLocation } from "react-router-dom";
import { buttonVariants, cn, Separator } from "@luixtech/ui";
import { BackLink } from "@/views/account/back-link";
import { MobileAccountHub } from "@/views/account/mobile-account-hub";
import { SECTIONS } from "@/views/account/sections";

export function AccountLayout() {
  const { pathname } = useLocation();
  const isHub = /^\/account\/?$/.test(pathname);
  const current = isHub ? SECTIONS[0].path : pathname;

  return (
    <div className="mx-auto w-full max-w-7xl px-3 py-4 sm:px-5 md:py-8 lg:px-6">
      {isHub && (
        <div className="space-y-3 md:hidden">
          <BackLink />
          <MobileAccountHub />
        </div>
      )}
      <div className="hidden space-y-1 md:block">
        <BackLink />
        <h1 className="pt-2 text-3xl font-black tracking-tight">Account Settings</h1>
        <p className="text-sm text-muted-foreground">
          Update your preferences and the appearance.
        </p>
        <Separator className="my-6" />
      </div>
      <div
        className={cn(
          "flex-col gap-6 md:flex lg:flex-row lg:gap-10",
          isHub && "hidden",
        )}
      >
        <nav
          aria-label="Account settings"
          className="hidden shrink-0 gap-1 md:flex lg:w-52 lg:flex-col"
        >
          {SECTIONS.map(({ path, title, icon }) => (
            <Link
              key={path}
              to={path}
              aria-current={path === current ? "page" : undefined}
              className={cn(
                buttonVariants({ variant: "ghost" }),
                "justify-start gap-2",
                path === current
                  ? "bg-accent font-semibold text-accent-foreground"
                  : "text-muted-foreground",
              )}
            >
              {icon}
              {title}
            </Link>
          ))}
        </nav>
        <div className="max-w-2xl min-w-0 flex-1">
          <Outlet />
        </div>
      </div>
    </div>
  );
}
