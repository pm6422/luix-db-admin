import { http } from "@/lib/api";
import {
  connectionPath,
  type Filter,
  type Place,
  type Sort,
} from "@/lib/databases";

export type ExportFormat = "csv" | "sql";

interface ExportForm {
  format: ExportFormat;
  name?: string;
  filters?: Filter[];
  sort?: Sort[];
  sql?: string;
  structure: boolean;
  data: boolean;
  csv: { delimiter: string; bom: boolean; protect: boolean };
}

/** Starts an export. The answer comes when there is something to download. */
export const prepareExport = (
  { connection, database, schema }: Place,
  form: ExportForm,
  signal: AbortSignal,
) =>
  http
    .post<{ id: string; name: string }>(
      `${connectionPath(connection)}/export`,
      { ...form, database, schema },
      { signal },
    )
    .then((r) => r.data);

/** Leaves the download to the browser, which writes it to the disk as it arrives. */
export function download(id: string) {
  const link = document.createElement("a");
  link.href = `/api/exports/${id}`;
  link.download = "";
  document.body.append(link);
  link.click();
  link.remove();
}
