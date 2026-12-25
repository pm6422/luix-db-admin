import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import {
  ActionIconButton,
  Badge,
  Button,
  ConfirmDialog,
  InlineLoading,
} from "@luixtech/ui";
import { DatabaseIcon as DatabaseBoldDuotone } from "@solar-icons/react/bold-duotone";
import {
  AddCircleIcon as AddCircleLinear,
  Pen2Icon as Pen2Linear,
  TrashBin2Icon as TrashBin2Linear,
} from "@solar-icons/react/linear";
import { ColorDot, ReadOnlyBadge } from "@/components/connection-badge";
import { ConnectionDialog } from "@/components/connection-dialog";
import { ErrorText } from "@/components/error-text";
import {
  connectionsApi,
  connectionsQuery,
  databaseKey,
  ENGINE_LABELS,
  type Connection,
} from "@/lib/databases";

export function HomePage() {
  const connections = useQuery(connectionsQuery);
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
    <div className="mx-auto flex w-full max-w-5xl flex-1 flex-col px-3 py-5 sm:px-5">
      {connections.data.length === 0 ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-4 text-center">
          <DatabaseBoldDuotone size={48} className="text-muted-foreground/60" />
          <h1 className="text-lg font-bold tracking-tight">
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
            <h1 className="text-lg font-bold tracking-tight">Connections</h1>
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
  );
}

function address(c: Connection): string {
  if (c.engine === "sqlite") return c.filePath;
  const user = c.username ? `${c.username}@` : "";
  return `${user}${c.host}:${c.port}${c.database ? `/${c.database}` : ""}`;
}

interface ConnectionCardProps {
  connection: Connection;
  onEdit: () => void;
}

function ConnectionCard({ connection, onEdit }: ConnectionCardProps) {
  const client = useQueryClient();
  const remove = async () => {
    await connectionsApi.remove(connection.key);
    client.removeQueries({ queryKey: databaseKey(connection.key) });
    await client.invalidateQueries({ queryKey: connectionsQuery.queryKey });
  };

  return (
    <li className="relative flex min-w-0 flex-col gap-3 rounded-xl border border-border bg-card p-4 transition-colors hover:bg-accent/50">
      <div className="flex items-center gap-2">
        <ColorDot color={connection.color} />
        <Link
          to={`/c/${encodeURIComponent(connection.key)}`}
          className="truncate font-semibold after:absolute after:inset-0 after:rounded-xl"
        >
          {connection.name}
        </Link>
      </div>
      <p
        title={address(connection)}
        className="truncate font-mono text-xs text-muted-foreground"
      >
        {address(connection)}
      </p>
      <div className="mt-auto flex h-8 items-center gap-1.5">
        <Badge variant="secondary">{ENGINE_LABELS[connection.engine]}</Badge>
        <ReadOnlyBadge connection={connection} />
        {connection.passwordLost && (
          <Badge variant="destructive">Password needed</Badge>
        )}
        {!connection.preset && (
          <div className="relative z-10 ml-auto flex gap-1">
            <ActionIconButton label="Edit" onClick={onEdit}>
              <Pen2Linear />
            </ActionIconButton>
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
          </div>
        )}
      </div>
    </li>
  );
}
