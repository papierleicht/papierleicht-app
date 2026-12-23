// Links from the app to papierleicht.de say that they come from the app and
// from where in it (utm_source=app, utm_medium=<place>, utm_content=<detail>),
// so the website's statistics can tell app users apart. They carry nothing
// about the user. Other addresses stay as they are.
const website = /^https:\/\/(www\.)?papierleicht\.de(?=[/?#]|$)/;

/** The address marked as a link from the app; a booking link names its plan. */
export function fromApp(url: string, place: string, detail = ""): string {
  if (!website.test(url)) return url;
  const link = new URL(url);
  link.searchParams.set("utm_source", "app");
  link.searchParams.set("utm_medium", place);
  const content = detail || link.searchParams.get("tarif") || "";
  if (content) link.searchParams.set("utm_content", content);
  return link.toString();
}
