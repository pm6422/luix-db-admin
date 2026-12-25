import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  Avatar,
  ConfirmDialog,
} from "@luixtech/ui";
import {
  Logout2Icon as Logout2BoldDuotone,
  UserIcon as UserBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { useAuth } from "@/lib/auth-context";
import { signOut } from "@/lib/sign-out";
import { SECTIONS } from "@/views/account/sections";

export function MobileAccountHub() {
  const { user } = useAuth();
  const navigate = useNavigate();

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3.5 rounded-2xl border border-border/40 bg-card/95 p-4 shadow-sm">
        <Avatar className="size-14 shrink-0 ring-1 ring-border">
          {user.picture ? (
            <img
              src={user.picture}
              alt=""
              referrerPolicy="no-referrer"
              className="size-full object-cover"
            />
          ) : (
            <div className="flex size-full items-center justify-center bg-muted">
              <UserBoldDuotone size={24} className="text-muted-foreground" />
            </div>
          )}
        </Avatar>
        <div className="min-w-0">
          <h1 className="truncate text-base font-black tracking-tight">
            {user.name}
          </h1>
          <p className="truncate text-xs text-muted-foreground">{user.email}</p>
        </div>
      </div>
      <AccountHubGroup title="Settings & Preferences">
        {SECTIONS.map(({ path, title, summary, icon }) => (
          <AccountHubRow
            key={path}
            title={title}
            description={summary}
            icon={icon}
            onClick={() => navigate(path)}
          />
        ))}
      </AccountHubGroup>
      <ConfirmDialog
        title="Sign Out?"
        message="Are you sure you want to sign out from this device?"
        onClickYes={signOut}
        variant="destructive"
        confirmText="Sign Out"
        cancelText="Cancel"
      >
        <button
          type="button"
          className="flex w-full items-center gap-3 rounded-2xl border border-border/30 bg-card/95 px-4 py-3 text-xs font-bold text-rose-500 shadow-sm hover:bg-rose-500/10"
        >
          <span className="flex size-8 items-center justify-center rounded-xl bg-rose-500/10">
            <Logout2BoldDuotone size={18} />
          </span>
          Sign Out
        </button>
      </ConfirmDialog>
    </div>
  );
}
