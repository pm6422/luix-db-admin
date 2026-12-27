import { switchAccountUrl } from "@luixtech/ui";

/** Signs out with a form, because the identity provider may answer with a redirect to its own page. */
export function signOut() {
  const form = document.createElement("form");
  form.method = "POST";
  form.action = "/api/auth/logout";
  document.body.appendChild(form);
  form.submit();
}

/**
 * Leads to the sign-in form, whoever is signed in. The current account stays until that is done.
 * Nothing without an identity provider.
 */
export function accountSwitcher(loginUrl: string | null) {
  if (!loginUrl) return undefined;
  return () => window.location.assign(switchAccountUrl(loginUrl));
}
