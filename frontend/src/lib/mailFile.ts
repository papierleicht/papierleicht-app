/** What an e-mail (.eml) tells a form. Nothing in it is loaded or opened. */

export interface MailInfo {
  subject: string;
  fromName: string;
  fromAddress: string;
  date: string;
  attachments: { name: string; invoice: boolean }[] | null;
}

export function isMail(name: string): boolean {
  return /\.eml$/i.test(name.trim());
}

export function mailPartner(mail: MailInfo): string {
  return mail.fromName || mail.fromAddress;
}

/** Says that a mail carries the real invoice, or "". */
export function mailAttachmentHint(mail: MailInfo, side: "in" | "out"): string {
  const names = (mail.attachments ?? []).filter((a) => a.invoice).map((a) => a.name);
  if (!names.length) return "";
  const list = names.join(", ");
  return side === "out"
    ? `An der E-Mail hängt ${list}. Ist das eine Rechnung, füge die E-Mail besser unter „Belege“ über „Prüfen & hinzufügen“ ein. Dann prüft die App sie.`
    : `An der E-Mail hängt ${list}. Die App bewahrt die ganze E-Mail mit Anhang auf.`;
}
