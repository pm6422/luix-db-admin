const KEY = "last-place";

/** The address of the page before the account settings, with the open tab. Survives a reload. */
export const readLastPlace = () => sessionStorage.getItem(KEY) ?? "/";

export function rememberPlace(path: string) {
  try {
    sessionStorage.setItem(KEY, path);
  } catch {
    // The storage is full: the link then leads to an older place.
  }
}
