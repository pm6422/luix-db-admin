import { useQuery } from "@tanstack/react-query";
import { Link, NavLink, Outlet, matchPath } from "react-router-dom";
import {
  Button,
  LuixTechFooter,
  Separator,
  buttonVariants,
  cn,
} from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { ArrowLeftIcon as ArrowLeftLinear } from "@solar-icons/react/linear";
import { connectionsQuery } from "@/lib/databases";
import { readLastPlace } from "@/lib/last-place";

const SECTIONS = [
  { title: "Display Preferences", href: "/account", Icon: SettingsBoldDuotone },
  { title: "Appearance", href: "/account/appearance", Icon: PaletteBoldDuotone },
];

export function AccountLayout() {
  return (
    <div className="flex flex-1 flex-col">
      <div className="w-full flex-1 px-3 py-4 sm:px-5 md:py-8">
        <div className="space-y-3">
          <BackLink />
          <div className="space-y-1">
            <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight text-foreground">
              Account Settings
            </h1>
            <p className="text-xs md:text-sm text-muted-foreground">
              Update your account, preferences, and console appearance.
            </p>
          </div>
        </div>
        <Separator className="my-4 md:my-6" />
        <div className="flex flex-col gap-6 lg:flex-row lg:gap-4">
          <nav
            aria-label="Account settings"
            className="flex shrink-0 gap-1 overflow-x-auto no-scrollbar lg:w-[200px] lg:flex-col"
          >
            {SECTIONS.map(({ title, href, Icon }) => (
              <NavLink
                key={href}
                to={href}
                end
                className={({ isActive }) =>
                  cn(
                    buttonVariants({ variant: "ghost" }),
                    "h-11 shrink-0 justify-start gap-3 md:h-9",
                    isActive && "bg-muted hover:bg-muted dark:hover:bg-muted",
                  )
                }
              >
                <Icon size={18} />
                {title}
              </NavLink>
            ))}
          </nav>
          <div className="min-w-0 flex-1">
            <Outlet />
          </div>
        </div>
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
