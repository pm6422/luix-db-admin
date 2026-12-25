import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ActionIconButton,
  Button,
  cn,
  InlineLoading,
  Input,
  Select,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@luixtech/ui";
import { StarIcon as StarBold } from "@solar-icons/react/bold";
import {
  AddCircleIcon as AddCircleLinear,
  CodeSquareIcon as CodeSquareLinear,
  DownloadMinimalisticIcon as DownloadLinear,
  EyeIcon as EyeLinear,
  StarIcon as StarLinear,
  TrashBinMinimalisticIcon as TrashBinMinimalisticLinear,
  Widget4Icon as Widget4Linear,
} from "@solar-icons/react/linear";
import { DropDatabaseDialog } from "@/components/drop-database-dialog";
import { ErrorText } from "@/components/error-text";
import { ExportDialog } from "@/components/export-dialog";
import { NewDatabaseDialog } from "@/components/new-database-dialog";
import { SelectList } from "@/components/select-list";
import {
  objectsQuery,
  schemasQuery,
  type Overview,
  type Place,
  type TableRef,
} from "@/lib/databases";

interface ObjectTreeProps {
  connection: string;
  readOnly: boolean;
  onDefault: (database: string) => Promise<void>;
  overview: Overview;
  active: Omit<TableRef, "connection"> | null;
  onOpen: (table: Omit<TableRef, "connection">) => void;
  onNewQuery: (place: Omit<Place, "connection">) => void;
  onDropped: (database: string) => void;
}

export function ObjectTree({
  connection,
  readOnly,
  onDefault,
  overview,
  active,
  onOpen,
  onNewQuery,
  onDropped,
}: ObjectTreeProps) {
  // What the user chose wins; otherwise the lists follow the visible table.
  const [chosenDatabase, setDatabase] = useState<string>();
  const [chosenSchema, setSchema] = useState<string>();
  const [search, setSearch] = useState("");
  const [creating, setCreating] = useState(false);
  const [dropping, setDropping] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [saving, setSaving] = useState(false);
  const choose = (value: string) => {
    setDatabase(value);
    setSchema(undefined);
  };

  const database = overview.databases
    ? (chosenDatabase ??
      (active?.database ||
        overview.database ||
        overview.databaseList[0] ||
        ""))
    : "";
  const schemas = useQuery({
    ...schemasQuery(connection, database),
    enabled: overview.schemas,
  });
  const schema = overview.schemas
    ? (chosenSchema ??
      (active?.database === database ? active.schema : schemas.data?.[0]) ??
      "")
    : "";

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="space-y-2 p-2">
        <div className="flex items-center gap-1">
          <Button
            size="sm"
            variant="outline"
            onClick={() => onNewQuery({ database, schema })}
            className="flex-1"
          >
            <CodeSquareLinear size={16} />
            New Query
          </Button>
          <ActionIconButton
            label={overview.schemas ? "Export schema" : "Export database"}
            disabled={overview.schemas ? !schema : overview.databases && !database}
            onClick={() => setExporting(true)}
          >
            <DownloadLinear />
          </ActionIconButton>
        </div>
        {overview.databases && (
          <div className="flex items-center gap-1">
            <Picker
              label="Database"
              value={database}
              options={overview.databaseList}
              onChange={choose}
            />
            <ActionIconButton
              label={
                database === overview.database
                  ? "Default database"
                  : "Set as default database"
              }
              disabled={!database || database === overview.database || saving}
              onClick={() => {
                setSaving(true);
                void onDefault(database).finally(() => setSaving(false));
              }}
            >
              {database === overview.database ? <StarBold /> : <StarLinear />}
            </ActionIconButton>
            {!readOnly && (
              <>
                <ActionIconButton
                  label="New database"
                  onClick={() => setCreating(true)}
                >
                  <AddCircleLinear />
                </ActionIconButton>
                {/* The connection starts in overview.database, so it has to stay. */}
                <ActionIconButton
                  label="Delete database"
                  disabled={!database || database === overview.database}
                  onClick={() => setDropping(true)}
                >
                  <TrashBinMinimalisticLinear />
                </ActionIconButton>
              </>
            )}
          </div>
        )}
        {exporting && (
          <ExportDialog
            source={{ place: { connection, database, schema } }}
            onClose={() => setExporting(false)}
          />
        )}
        {creating && (
          <NewDatabaseDialog
            connection={connection}
            onCreated={choose}
            onClose={() => setCreating(false)}
          />
        )}
        {dropping && (
          <DropDatabaseDialog
            connection={connection}
            name={database}
            onDropped={() => {
              setDatabase(undefined);
              setSchema(undefined);
              onDropped(database);
            }}
            onClose={() => setDropping(false)}
          />
        )}
        {overview.schemas && schemas.data && (
          <Picker
            label="Schema"
            value={schema}
            options={schemas.data}
            onChange={setSchema}
          />
        )}
        <Input
          type="search"
          aria-label="Search tables"
          placeholder="Search tables"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="h-8 text-xs"
        />
      </div>
      {schemas.isError ? (
        <ErrorText
          error={schemas.error}
          onRetry={() => void schemas.refetch()}
        />
      ) : overview.schemas && !schema ? (
        <InlineLoading text="Loading..." />
      ) : (
        <Objects
          place={{ connection, database, schema }}
          search={search}
          active={active}
          onOpen={onOpen}
        />
      )}
    </div>
  );
}

interface PickerProps {
  label: string;
  value: string;
  options: string[];
  onChange: (value: string) => void;
}

export function Picker({ label, value, options, onChange }: PickerProps) {
  // The configured database may be missing in the list, e.g. without permission to see it.
  const all = value && !options.includes(value) ? [value, ...options] : options;
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger aria-label={label} size="sm" className="w-full min-w-0 text-xs">
        {/* A long value takes the room of the label. */}
        <span className="min-w-0 shrink-[1000] truncate text-muted-foreground">
          {label}
        </span>
        <span title={value} className="ml-auto min-w-0 truncate">
          <SelectValue />
        </span>
      </SelectTrigger>
      <SelectList>
        {all.map((option) => (
          <SelectItem key={option} value={option}>
            {option}
          </SelectItem>
        ))}
      </SelectList>
    </Select>
  );
}

interface ObjectsProps {
  place: Place;
  search: string;
  active: Omit<TableRef, "connection"> | null;
  onOpen: ObjectTreeProps["onOpen"];
}

function Objects({ place, search, active, onOpen }: ObjectsProps) {
  const objects = useQuery(objectsQuery(place));
  if (objects.isPending) return <InlineLoading text="Loading..." />;
  if (objects.isError) {
    return (
      <ErrorText
        error={objects.error}
        onRetry={() => void objects.refetch()}
      />
    );
  }
  const words = search.toLowerCase();
  const found = objects.data.filter((o) => o.name.toLowerCase().includes(words));
  if (found.length === 0) {
    return (
      <p className="p-4 text-center text-xs text-muted-foreground">
        {objects.data.length ? "Nothing found" : "No tables"}
      </p>
    );
  }
  return (
    <ul className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
      {found.map((object) => {
        const isActive =
          active?.name === object.name &&
          active.schema === place.schema &&
          active.database === place.database;
        const Icon = object.kind.endsWith("view") ? EyeLinear : Widget4Linear;
        return (
          <li key={object.name}>
            <button
              type="button"
              title={object.comment || object.name}
              aria-current={isActive ? "page" : undefined}
              onClick={() =>
                onOpen({
                  database: place.database,
                  schema: place.schema,
                  name: object.name,
                })
              }
              className={cn(
                "flex h-9 w-full items-center gap-2 rounded-md px-2 text-left text-xs md:h-7",
                isActive
                  ? "bg-accent font-semibold text-accent-foreground"
                  : "hover:bg-accent/50",
              )}
            >
              <Icon size={14} className="shrink-0 text-muted-foreground" />
              <span className="truncate">{object.name}</span>
              {object.estimatedRows !== null && (
                <span className="ml-auto shrink-0 text-muted-foreground/70 tabular-nums">
                  {compact.format(object.estimatedRows)}
                </span>
              )}
            </button>
          </li>
        );
      })}
    </ul>
  );
}

const compact = new Intl.NumberFormat("en", { notation: "compact" });
