import { useState } from "react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@luixtech/ui";
import { DataView } from "@/components/data-view";
import { DdlView, StructureView } from "@/components/structure-view";
import type { TableRef } from "@/lib/databases";

// Same look as SELECTED, which cannot be used for a state of the component.
const VIEW =
  "px-3 text-xs data-[state=active]:bg-violet-500/10 data-[state=active]:text-violet-600 data-[state=active]:shadow-none dark:data-[state=active]:border-transparent dark:data-[state=active]:bg-violet-500/15 dark:data-[state=active]:text-violet-400"; // luix-style-ignore: DB Admin brand violet selection accent

export function TableView({ table, tab }: { table: TableRef; tab: string }) {
  const [view, setView] = useState("data");
  return (
    <Tabs
      value={view}
      onValueChange={setView}
      className="min-h-0 flex-1 gap-0"
    >
      <div className="shrink-0 px-2 pt-2 sm:px-3">
        <TabsList className="h-8 gap-1 bg-transparent p-0">
          <TabsTrigger value="data" className={VIEW}>
            Data
          </TabsTrigger>
          <TabsTrigger value="structure" className={VIEW}>
            Structure
          </TabsTrigger>
          <TabsTrigger value="ddl" className={VIEW}>
            DDL
          </TabsTrigger>
        </TabsList>
      </div>
      {/* Stays mounted, so filters and position survive a look at the structure. */}
      <TabsContent
        value="data"
        forceMount
        className="flex min-h-0 flex-1 flex-col data-[state=inactive]:hidden"
      >
        <DataView table={table} tab={tab} />
      </TabsContent>
      <TabsContent value="structure" className="min-h-0 flex-1 overflow-auto">
        <StructureView table={table} />
      </TabsContent>
      <TabsContent value="ddl" className="min-h-0 flex-1 overflow-auto">
        <DdlView table={table} />
      </TabsContent>
    </Tabs>
  );
}
