import { toast } from "sonner";

/** Returns whether it worked, and explains it if not. */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // Browsers allow it only over HTTPS and on localhost.
    toast.error("The browser does not allow copying here.");
    return false;
  }
}
