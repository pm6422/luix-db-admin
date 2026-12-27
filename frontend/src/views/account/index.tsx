import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { LuixTechFooter, SideNavLayout } from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";

const SECTIONS = [
  {
    title: "Display Preferences",
    href: "/account",
    icon: <SettingsBoldDuotone size={18} />,
  },
  {
    title: "Appearance",
    href: "/account/appearance",
    icon: <PaletteBoldDuotone size={18} />,
  },
];

export function AccountLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();

  return (
    <div className="flex flex-1 flex-col">
      <div className="w-full flex-1 px-3 py-4 sm:px-5 md:py-8">
        <SideNavLayout
          title="Account Settings"
          description="Update your account, preferences, and appearance."
          items={SECTIONS}
          pathname={pathname}
          onNavigate={navigate}
        >
          <Outlet />
        </SideNavLayout>
      </div>
      <LuixTechFooter appName="Luix DB Admin" />
    </div>
  );
}
