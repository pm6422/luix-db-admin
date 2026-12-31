import axios from "axios";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createBrowserRouter, RouterProvider } from "react-router-dom";
import { ThemeProvider, Toaster, TooltipProvider } from "@luixtech/ui";
import { IconContext } from "@phosphor-icons/react";
import { App } from "./app";
import "./main.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      // An answer from the server does not get better by asking again.
      retry: (count, error) =>
        count < 1 && axios.isAxiosError(error) && !error.response,
      refetchOnWindowFocus: false,
    },
  },
});

// A router object, because only that can ask before unsaved changes are lost.
const router = createBrowserRouter([{ path: "*", element: <App /> }]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <IconContext.Provider value={{ weight: "fill" }}>
        <ThemeProvider defaultTheme="dark" storageKey="ui-theme">
          <TooltipProvider delayDuration={200}>
            <RouterProvider router={router} />
            <Toaster />
          </TooltipProvider>
        </ThemeProvider>
      </IconContext.Provider>
    </QueryClientProvider>
  </StrictMode>,
);
