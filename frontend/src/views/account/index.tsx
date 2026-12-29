import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { LuixTechFooter, AccountSettingsLayout } from "@luixtech/ui";
import { useAuth } from "@/lib/auth-context";
import { MobileAccountHub } from "./mobile-account-hub";

export function AccountLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { config } = useAuth();

  return (
    <div className="flex flex-1 flex-col">
      <div className="mx-auto w-full max-w-7xl flex-1 px-3 py-4 sm:px-5 md:py-5 lg:px-6">
        <AccountSettingsLayout
          pathname={pathname}
          onNavigate={navigate}
          oidcOrigin={config.oidcOrigin}
          mobileHub={<MobileAccountHub />}
        >
          <Outlet />
        </AccountSettingsLayout>
      </div>
      <LuixTechFooter appName="Luix DB Admin" className="hidden md:block" />
    </div>
  );
}
