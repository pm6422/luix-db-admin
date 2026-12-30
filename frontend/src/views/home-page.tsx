import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import {
  ActionIconButton,
  Button,
  cn,
  ConfirmDialog,
  InlineLoading,
  LuixTechFooter,
  getErrorMessage,
  StatusBadge,
} from "@luixtech/ui";
import { DatabaseIcon as DatabaseBoldDuotone } from "@solar-icons/react/bold-duotone";
import {
  AddCircleIcon as AddCircleLinear,
  Pen2Icon as Pen2Linear,
  PowerIcon as PowerLinear,
  TrashBin2Icon as TrashBin2Linear,
} from "@solar-icons/react/linear";
import { ConnectionName, ReadOnlyBadge } from "@/components/connection-badge";
import { ConnectionDialog } from "@/components/connection-dialog";
import { EngineLogo } from "@/components/engine-logo";
import { ErrorText } from "@/components/error-text";
import {
  connectionsApi,
  connectionsQuery,
  databaseKey,
  ENGINE_LABELS,
  type Connection,
} from "@/lib/databases";

export function HomePage() {
  // What is connected changes elsewhere.
  const connections = useQuery({
    ...connectionsQuery,
    refetchOnMount: "always",
    refetchOnWindowFocus: true,
  });
  const [editing, setEditing] = useState<Connection | "new" | null>(null);

  if (connections.isPending) {
    return <InlineLoading text="Loading connections..." />;
  }
  if (connections.isError) {
    return (
      <ErrorText
        error={connections.error}
        onRetry={() => void connections.refetch()}
      />
    );
  }

  const addButton = (
    <Button onClick={() => setEditing("new")}>
      <AddCircleLinear size={18} />
      Add Connection
    </Button>
  );
  return (
    <div className="flex flex-1 flex-col">
      <div className="flex w-full flex-1 flex-col px-3 py-5 sm:px-5">
        {connections.data.length === 0 ? (
          <div className="flex flex-1 flex-col items-center justify-center gap-4 text-center">
            <DatabaseBoldDuotone size={48} className="text-muted-foreground/60" />
            <h1 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">
              No connections yet
            </h1>
            <p className="max-w-sm text-sm text-muted-foreground">
              Add a PostgreSQL or MySQL server, or a SQLite file.
            </p>
            {addButton}
          </div>
        ) : (
          <>
            <div className="mb-5 flex items-center justify-between gap-3">
              <h1 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">Connections</h1>
              {addButton}
            </div>
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {connections.data.map((connection) => (
                <ConnectionCard
                  key={connection.key}
                  connection={connection}
                  onEdit={() => setEditing(connection)}
                />
              ))}
            </ul>
          </>
        )}
        {editing && (
          <ConnectionDialog
            connection={editing === "new" ? undefined : editing}
            onClose={() => setEditing(null)}
          />
        )}
      </div>
      <LuixTechFooter appName="Luix DB Admin" className="hidden md:block" />
    </div>
  );
}

function address(c: Connection): string {
  if (c.engine === "sqlite") return c.filePath;
  const user = c.username ? `${c.username}@` : "";
  return `${user}${c.host}:${c.port}${c.database ? `/${c.database}` : ""}`;
}

const ENGINE_TINTS: Record<Connection["engine"], string> = {
  postgres: "bg-blue-500/10",
  mysql: "bg-amber-500/10",
  sqlite: "bg-emerald-500/10",
};

interface ConnectionCardProps {
  connection: Connection;
  onEdit: () => void;
}

function ConnectionCard({ connection, onEdit }: ConnectionCardProps) {
  const client = useQueryClient();
  const disconnect = async () => {
    try {
      await connectionsApi.disconnect(connection.key);
      client.removeQueries({ queryKey: databaseKey(connection.key) });
    } catch (error) {
      toast.error(getErrorMessage(error, "That failed."));
    }
    await client.invalidateQueries({ queryKey: connectionsQuery.queryKey });
  };
  const remove = async () => {
    await connectionsApi.remove(connection.key);
    client.removeQueries({ queryKey: databaseKey(connection.key) });
    await client.invalidateQueries({ queryKey: connectionsQuery.queryKey });
  };

  return (
    <li className="group relative flex min-w-0 items-center gap-4 rounded-2xl bg-muted/70 p-4 transition-colors hover:bg-muted dark:bg-muted/40 dark:hover:bg-muted/70">
      <div
        className={cn(
          "relative flex size-12 shrink-0 items-center justify-center rounded-xl",
          ENGINE_TINTS[connection.engine],
        )}
      >
        <EngineLogo engine={connection.engine} className="size-6" />
        {connection.connected && (
          <span
            aria-hidden="true"
            className="absolute -right-0.5 -bottom-0.5 size-2.5 rounded-full bg-emerald-500 shadow-[0_0_8px_2px] shadow-emerald-500/60"
          />
        )}
      </div>
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex items-center gap-2">
          <Link
            to={`/c/${encodeURIComponent(connection.key)}`}
            // The link covers the whole card, so only its own title shows.
            title={[
              ENGINE_LABELS[connection.engine],
              address(connection),
              connection.connected && "Connected",
            ]
              .filter(Boolean)
              .join(" · ")}
            className="min-w-0 font-semibold after:absolute after:inset-0 after:rounded-2xl"
          >
            <ConnectionName connection={connection} />
          </Link>
        </div>
        <p className="truncate text-xs text-muted-foreground">
          {address(connection)}
        </p>
        {(connection.readOnly || connection.passwordLost) && (
          <div className="flex flex-wrap gap-1.5 pt-1">
            <ReadOnlyBadge connection={connection} />
            {connection.passwordLost && (
              <StatusBadge tone="amber">Password needed</StatusBadge>
            )}
          </div>
        )}
      </div>
      <div className="relative z-10 flex shrink-0 gap-1">
        {connection.connected && (
          <ActionIconButton label="Disconnect" onClick={() => void disconnect()}>
            <PowerLinear />
          </ActionIconButton>
        )}
        <ActionIconButton label="Edit" onClick={onEdit}>
          <Pen2Linear />
        </ActionIconButton>
        {!connection.preset && (
          <ConfirmDialog
            title="Delete Connection?"
            message={`"${connection.name}" is removed from this application. The database itself is not changed.`}
            variant="destructive"
            confirmText="Delete"
            onClickYes={remove}
          >
            <ActionIconButton label="Delete">
              <TrashBin2Linear />
            </ActionIconButton>
          </ConfirmDialog>
        )}
      </div>
    </li>
  );
}
