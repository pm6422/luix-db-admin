import { useId, useState, type FormEvent, type ReactNode } from "react";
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
} from "@luixtech/ui";
import { ColorDot, COLORS } from "@/components/connection-badge";
import { SelectList } from "@/components/select-list";
import { errorMessage } from "@/lib/api";
import {
  connectionsApi,
  connectionsQuery,
  databaseKey,
  ENGINE_LABELS,
  sqliteFilesQuery,
  type Connection,
  type ConnectionForm,
  type EngineName,
  type TlsMode,
} from "@/lib/databases";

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
  const [form, setForm] = useState<ConnectionForm>(() =>
    connection
      ? {
          name: connection.name,
          engine: connection.engine,
          host: connection.host,
          port: connection.port,
          username: connection.username,
          password: connection.hasPassword ? null : "",
          database: connection.database,
          filePath: connection.filePath,
          tlsMode: connection.tlsMode,
          tlsCa: connection.tlsCa,
          readOnly: connection.readOnly,
          color: connection.color,
        }
      : EMPTY,
  );
  const [busy, setBusy] = useState<"test" | "save" | null>(null);
  const [result, setResult] = useState<{ ok: boolean; text: string }>();
  const isFile = form.engine === "sqlite";
  const { data: files = [] } = useQuery({
    ...sqliteFilesQuery,
    enabled: isFile,
  });

  const change = (values: Partial<ConnectionForm>) => {
    setForm((current) => ({ ...current, ...values }));
    setResult(undefined);
  };

  const run = async (action: "test" | "save") => {
    setBusy(action);
    setResult(undefined);
    try {
      if (action === "test") {
        const version = await connectionsApi.test(connection?.key ?? "", form);
        setResult({ ok: true, text: `Connected to ${version}` });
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
      setResult({ ok: false, text: errorMessage(error, "That failed.") });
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
      >
        <form onSubmit={submit} className="grid gap-4 sm:grid-cols-6">
          <Field label="Database type" className="sm:col-span-3">
            {(id) => (
              <Select
                value={form.engine}
                onValueChange={(engine: EngineName) =>
                  change({ engine, port: PORTS[engine] })
                }
              >
                <SelectTrigger id={id} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectList>
                  {Object.entries(ENGINE_LABELS).map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectList>
              </Select>
            )}
          </Field>
          <Field label="Name" className="sm:col-span-3">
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
                files.length
                  ? undefined
                  : "No files found. Mount the folder of the database into the container, see the README."
              }
              className="sm:col-span-6"
            >
              {(id) => (
                <>
                  <Input
                    id={id}
                    list={`${id}-files`}
                    value={form.filePath}
                    onChange={(e) => change({ filePath: e.target.value })}
                    placeholder="/databases/app/app.db"
                    required
                  />
                  <datalist id={`${id}-files`}>
                    {files.map((file) => (
                      <option key={file} value={file} />
                    ))}
                  </datalist>
                  {form.filePath && !files.includes(form.filePath) && (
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
              <Field label="Host" className="sm:col-span-4">
                {(id) => (
                  <Input
                    id={id}
                    value={form.host}
                    onChange={(e) => change({ host: e.target.value })}
                    autoCapitalize="none"
                    required
                  />
                )}
              </Field>
              <Field label="Port" className="sm:col-span-2">
                {(id) => (
                  <Input
                    id={id}
                    inputMode="numeric"
                    value={form.port || ""}
                    onChange={(e) =>
                      change({ port: Number(e.target.value.replace(/\D/g, "")) })
                    }
                    required
                  />
                )}
              </Field>
              <Field label="Username" className="sm:col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    value={form.username}
                    onChange={(e) => change({ username: e.target.value })}
                    autoCapitalize="none"
                    autoComplete="off"
                  />
                )}
              </Field>
              <Field label="Password" className="sm:col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    type="password"
                    value={form.password ?? ""}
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
              <Field label="Database (optional)" className="sm:col-span-3">
                {(id) => (
                  <Input
                    id={id}
                    value={form.database}
                    onChange={(e) => change({ database: e.target.value })}
                    placeholder={form.engine === "postgres" ? "postgres" : ""}
                    autoCapitalize="none"
                  />
                )}
              </Field>
              <Field label="TLS" className="sm:col-span-3">
                {(id) => (
                  <Select
                    value={form.tlsMode}
                    onValueChange={(tlsMode: TlsMode) => change({ tlsMode })}
                  >
                    <SelectTrigger id={id} className="w-full">
                      <SelectValue />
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
                  className="sm:col-span-6"
                >
                  {(id) => (
                    <Textarea
                      id={id}
                      value={form.tlsCa}
                      onChange={(e) => change({ tlsCa: e.target.value })}
                      placeholder="-----BEGIN CERTIFICATE-----"
                      className="max-h-40 font-mono text-xs"
                    />
                  )}
                </Field>
              )}
            </>
          )}

          <Field label="Color" className="sm:col-span-3">
            {(id) => (
              <div id={id} role="group" className="flex h-9 items-center gap-2">
                {Object.keys(COLORS).map((color) => (
                  <button
                    key={color}
                    type="button"
                    aria-label={color || "none"}
                    aria-pressed={form.color === color}
                    onClick={() => change({ color })}
                    className={cn(
                      "flex size-7 items-center justify-center rounded-full border border-transparent",
                      form.color === color && "border-foreground/60",
                    )}
                  >
                    <ColorDot color={color} className="size-4" />
                  </button>
                ))}
              </div>
            )}
          </Field>
          <Field
            label="Read-only"
            hint="Prevents changes by mistake."
            className="sm:col-span-3"
          >
            {(id) => (
              <Switch
                id={id}
                checked={form.readOnly}
                onCheckedChange={(readOnly) => change({ readOnly })}
              />
            )}
          </Field>

          {result && (
            <p
              role="status"
              className={cn(
                "text-sm break-words sm:col-span-6",
                result.ok ? "text-emerald-500" : "text-rose-500",
              )}
            >
              {result.text}
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-2 sm:col-span-6">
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
              loading={busy === "save"}
              disabled={busy !== null}
            >
              Save
            </LoadingButton>
          </div>
        </form>
      </BaseDialog>
    </Dialog>
  );
}

interface FieldProps {
  label: string;
  hint?: string;
  className?: string;
  children: (id: string) => ReactNode;
}

function Field({ label, hint, className, children }: FieldProps) {
  const id = useId();
  return (
    <div className={cn("min-w-0 space-y-1.5", className)}>
      <Label htmlFor={id}>{label}</Label>
      {children(id)}
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}
