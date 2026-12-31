import { useId, useState, type FormEvent, type ReactNode } from "react";
import { CheckIcon } from "@phosphor-icons/react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BaseDialog,
  Button,
  Checkbox,
  cn,
  Dialog,
  Input,
  Label,
  LoadingButton,
  Select,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
  Textarea,
  getErrorMessage,
} from "@luixtech/ui";
import { COLORS } from "@/components/connection-badge";
import { EngineLogo } from "@/components/engine-logo";
import { SelectList } from "@/components/select-list";
import {
  connectionsApi,
  connectionsQuery,
  databaseKey,
  ENGINE_LABELS,
  formOf,
  sqliteFilesQuery,
  type Connection,
  type ConnectionForm,
  type EngineName,
  type TlsMode,
} from "@/lib/databases";

const ENGINES: EngineName[] = ["postgres", "mysql", "sqlite"];

const PORTS: Record<EngineName, number> = {
  postgres: 5432,
  mysql: 3306,
  sqlite: 0,
};

const TLS_LABELS: Record<TlsMode, string> = {
  disable: "Off",
  require: "Encrypted, server not verified",
  "verify-full": "Encrypted, server verified",
};

const EMPTY: ConnectionForm = {
  name: "",
  engine: "postgres",
  host: "",
  port: PORTS.postgres,
  username: "",
  password: "",
  database: "",
  filePath: "",
  tlsMode: "disable",
  tlsCa: "",
  readOnly: false,
  color: "",
};

interface ConnectionDialogProps {
  /** The connection to edit; none to add one. */
  connection?: Connection;
  onClose: () => void;
}

export function ConnectionDialog({
  connection,
  onClose,
}: ConnectionDialogProps) {
  const client = useQueryClient();
  const formId = useId();
  const [form, setForm] = useState<ConnectionForm>(() =>
    connection ? formOf(connection) : EMPTY,
  );
  const [busy, setBusy] = useState<"test" | "save" | null>(null);
  const [result, setResult] = useState<{ ok: boolean; text: string }>();
  const preset = connection?.preset ?? false;
  const isFile = form.engine === "sqlite";
  // The databases to choose from: those of the last test, or of the connection as it is stored.
  const [found, setFound] = useState<string[]>();
  const stored = useQuery({
    queryKey: ["connection-databases", connection?.key],
    queryFn: ({ signal }) =>
      connectionsApi
        .test(connection!.key, formOf(connection!), signal)
        .then((r) => r.databaseList ?? []),
    enabled: connection !== undefined && !isFile && !connection.passwordLost,
    staleTime: 0,
    gcTime: 0,
    retry: false,
  });
  const sameServer =
    connection !== undefined &&
    form.engine === connection.engine &&
    form.host === connection.host &&
    form.port === connection.port &&
    form.username === connection.username;
  const databases = found ?? (sameServer ? stored.data : undefined) ?? [];
  const { data: files = [] } = useQuery({
    ...sqliteFilesQuery,
    enabled: isFile,
  });

  const change = (values: Partial<ConnectionForm>) => {
    if (["engine", "host", "port", "username"].some((name) => name in values)) {
      setFound(undefined); // another server has other databases
    }
    setForm((current) => ({ ...current, ...values }));
    setResult(undefined);
  };

  const run = async (action: "test" | "save") => {
    setBusy(action);
    setResult(undefined);
    try {
      if (action === "test") {
        const tested = await connectionsApi.test(connection?.key ?? "", form);
        setFound(tested.databaseList ?? []);
        setResult({ ok: true, text: `Connected to ${tested.version}` });
        return;
      }
      if (connection) {
        await connectionsApi.update(connection.key, form);
        client.removeQueries({ queryKey: databaseKey(connection.key) });
      } else {
        await connectionsApi.create(form);
      }
      await client.invalidateQueries({ queryKey: connectionsQuery.queryKey });
      onClose();
    } catch (error) {
      setResult({ ok: false, text: getErrorMessage(error, "That failed.") });
    } finally {
      setBusy(null);
    }
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    void run("save");
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <BaseDialog
        title={connection ? "Edit Connection" : "Add Connection"}
        closeOnOutsideClick={false}
        className="max-h-[90dvh]"
        footerClassName="flex-wrap px-4 md:px-6"
        footer={
          <>
            {result && (
              <p
                role="status"
                className={cn(
                  "max-h-24 basis-full overflow-y-auto text-sm break-words",
                  result.ok ? "text-emerald-500" : "text-rose-500",
                )}
              >
                {result.text}
              </p>
            )}
            <LoadingButton
              type="button"
              variant="outline"
              loading={busy === "test"}
              disabled={busy !== null}
              onClick={() => void run("test")}
              className="mr-auto"
            >
              Test
            </LoadingButton>
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <LoadingButton
              type="submit"
              form={formId}
              loading={busy === "save"}
              disabled={busy !== null}
            >
              Save
            </LoadingButton>
          </>
        }
      >
        <form
          id={formId}
          onSubmit={submit}
          className="grid grid-cols-6 gap-x-3 gap-y-4 sm:gap-x-4"
        >
          {preset && (
            <p className="text-xs text-muted-foreground col-span-6">
              {isFile ? "The file is" : "Server and user are"} set in the
              environment variables of this application, and can only be changed
              there.
            </p>
          )}
          <Field label="Database type" className="col-span-3">
            {(id) => (
              <Select
                value={form.engine}
                disabled={preset}
                onValueChange={(engine: EngineName) =>
                  change({ engine, port: PORTS[engine] })
                }
              >
                <SelectTrigger id={id} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectList>
                  {ENGINES.map((engine) => (
                    <SelectItem key={engine} value={engine}>
                      <EngineLogo engine={engine} />
                      {ENGINE_LABELS[engine]}
                    </SelectItem>
                  ))}
                </SelectList>
              </Select>
            )}
          </Field>
          <Field label="Name" className="col-span-3">
            {(id) => (
              <Input
                id={id}
                value={form.name}
                onChange={(e) => change({ name: e.target.value })}
                autoFocus
                required
              />
            )}
          </Field>

          {isFile ? (
            <Field
              label="File"
              hint={
                files.length || preset
                  ? undefined
                  : "No files found. Mount the folder of the database into the container, see the README."
              }
              className="col-span-6"
            >
              {(id) => (
                <>
                  <Input
                    id={id}
                    list={`${id}-files`}
                    value={form.filePath}
                    disabled={preset}
                    onChange={(e) => change({ filePath: e.target.value })}
                    placeholder="/databases/app/app.db"
                    required
                  />
                  <datalist id={`${id}-files`}>
                    {files.map((file) => (
                      <option key={file} value={file} />
                    ))}
                  </datalist>
                  {!preset && form.filePath && !files.includes(form.filePath) && (
                    <label className="flex items-center gap-2 pt-1 text-xs">
                      <Checkbox
                        checked={form.createFile ?? false}
                        onCheckedChange={(checked) =>
                          change({ createFile: checked === true })
                        }
                      />
                      Create this file if it does not exist
                    </label>
                  )}
                </>
              )}
            </Field>
          ) : (
            <>
              <Field label="Host" className="col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    value={form.host}
                    disabled={preset}
                    onChange={(e) => change({ host: e.target.value })}
                    autoCapitalize="none"
                    required
                  />
                )}
              </Field>
              <Field label="Port" className="col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    inputMode="numeric"
                    value={form.port || ""}
                    disabled={preset}
                    onChange={(e) =>
                      change({ port: Number(e.target.value.replace(/\D/g, "")) })
                    }
                    required
                  />
                )}
              </Field>
              <Field label="Username" className="col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    value={form.username}
                    disabled={preset}
                    onChange={(e) => change({ username: e.target.value })}
                    autoCapitalize="none"
                    autoComplete="off"
                  />
                )}
              </Field>
              <Field label="Password" className="col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    type="password"
                    value={form.password ?? ""}
                    disabled={preset}
                    onChange={(e) =>
                      change({
                        password:
                          e.target.value || (connection?.hasPassword ? null : ""),
                      })
                    }
                    placeholder={
                      form.password === null
                        ? connection?.passwordLost
                          ? "Enter it again"
                          : "Unchanged"
                        : ""
                    }
                    autoComplete="new-password"
                  />
                )}
              </Field>
              <Field label="Default database" className="col-span-3">
                {(id) =>
                  databases.length > 0 ? (
                    <DatabaseSelect
                      id={id}
                      value={form.database}
                      options={databases}
                      none={
                        preset
                          ? "As in the environment"
                          : form.engine === "postgres"
                            ? "Automatic (postgres)"
                            : "None"
                      }
                      onChange={(database) =>
                        setForm((current) => ({ ...current, database }))
                      }
                    />
                  ) : (
                    <Input
                      id={id}
                      value={form.database}
                      onChange={(e) => change({ database: e.target.value })}
                      placeholder={
                        preset
                          ? "As in the environment"
                          : form.engine === "postgres"
                            ? "postgres"
                            : "Optional"
                      }
                      autoCapitalize="none"
                    />
                  )
                }
              </Field>
              <Field label="TLS" className="col-span-3">
                {(id) => (
                  <Select
                    value={form.tlsMode}
                    disabled={preset}
                    onValueChange={(tlsMode: TlsMode) => change({ tlsMode })}
                  >
                    <SelectTrigger id={id} className="w-full min-w-0">
                      <span className="min-w-0 truncate">
                        <SelectValue />
                      </span>
                    </SelectTrigger>
                    <SelectList>
                      {Object.entries(TLS_LABELS).map(([value, label]) => (
                        <SelectItem key={value} value={value}>
                          {label}
                        </SelectItem>
                      ))}
                    </SelectList>
                  </Select>
                )}
              </Field>
              {form.tlsMode === "verify-full" && (
                <Field
                  label="CA certificate (optional)"
                  className="col-span-6"
                >
                  {(id) => (
                    <Textarea
                      id={id}
                      value={form.tlsCa}
                      disabled={preset}
                      onChange={(e) => change({ tlsCa: e.target.value })}
                      placeholder="-----BEGIN CERTIFICATE-----"
                      className="max-h-40 font-mono text-xs"
                    />
                  )}
                </Field>
              )}
            </>
          )}

          <Field label="Color" className="col-span-3">
            {(id) => (
              <div id={id} role="group" className="flex h-9 gap-2">
                {Object.entries(COLORS).map(([color, background]) => {
                  const selected = form.color === color;
                  return (
                    <button
                      key={color}
                      type="button"
                      aria-label={color || "none"}
                      aria-pressed={selected}
                      onClick={() => change({ color })}
                      className="group flex flex-1 cursor-pointer items-center rounded-full"
                    >
                      <span
                        className={cn(
                          "flex h-6 w-full items-center justify-center rounded-full transition-opacity",
                          background,
                          !selected && "opacity-50 group-hover:opacity-80",
                        )}
                      >
                        {selected && (
                          <CheckIcon
                            weight="bold"
                            size={14}
                            className="text-white"
                          />
                        )}
                      </span>
                    </button>
                  );
                })}
              </div>
            )}
          </Field>
          <Field
            label="Read-only"
            hint="Prevents changes by mistake."
            hintClassName="max-sm:hidden"
            className="col-span-3"
          >
            {(id) => (
              <div className="flex h-9 items-center">
                <Switch
                  id={id}
                  checked={form.readOnly}
                  onCheckedChange={(readOnly) => change({ readOnly })}
                />
              </div>
            )}
          </Field>
        </form>
      </BaseDialog>
    </Dialog>
  );
}

// Not a possible name, because names are trimmed. An option cannot have an empty value.
const NONE = " ";

interface DatabaseSelectProps {
  id: string;
  value: string;
  options: string[];
  /** What no choice means. */
  none: string;
  onChange: (value: string) => void;
}

function DatabaseSelect({
  id,
  value,
  options,
  none,
  onChange,
}: DatabaseSelectProps) {
  // The configured one may be missing, e.g. without permission to see it.
  const all = value && !options.includes(value) ? [value, ...options] : options;
  return (
    <Select
      value={value || NONE}
      onValueChange={(next) => onChange(next === NONE ? "" : next)}
    >
      <SelectTrigger id={id} className="w-full min-w-0">
        <span className="min-w-0 truncate">
          <SelectValue />
        </span>
      </SelectTrigger>
      <SelectList>
        <SelectItem value={NONE} className="text-muted-foreground">
          {none}
        </SelectItem>
        {all.map((option) => (
          <SelectItem key={option} value={option}>
            {option}
          </SelectItem>
        ))}
      </SelectList>
    </Select>
  );
}

interface FieldProps {
  label: string;
  hint?: string;
  hintClassName?: string;
  className?: string;
  children: (id: string) => ReactNode;
}

function Field({
  label,
  hint,
  hintClassName,
  className,
  children,
}: FieldProps) {
  const id = useId();
  return (
    <div className={cn("flex min-w-0 flex-col gap-1.5", className)}>
      <Label htmlFor={id}>{label}</Label>
      {children(id)}
      {hint && (
        <p className={cn("text-xs text-muted-foreground", hintClassName)}>{hint}</p>
      )}
    </div>
  );
}
