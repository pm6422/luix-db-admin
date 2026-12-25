/** Signs out with a form, because the identity provider may answer with a redirect to its own page. */
export function signOut() {
  const form = document.createElement("form");
  form.method = "POST";
  form.action = "/open-api/auth/logout";
  document.body.appendChild(form);
  form.submit();
}
