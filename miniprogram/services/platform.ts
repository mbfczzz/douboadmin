// The Android app (微信「多端应用」) runs this same code. Conditional
// compilation (开发者工具「启用条件编译」) keeps the MP block only in the
// mini-program; the app also reports its own host (wx.getAppBaseInfo().host.env
// is "SAAASDK" there). Everything app-only branches on inApp(), so the
// mini-program — and the tests, which see the code uncompiled — never take it.
let compiledForApp = true;
// #if MP
compiledForApp = false;
// #endif

export function inApp(): boolean {
  let host = "";
  try {
    host = (wx.getAppBaseInfo?.() as { host?: { env?: string } } | undefined)?.host?.env || "";
  } catch {
    host = "";
  }
  return host === "SAAASDK" || (compiledForApp && typeof (wx as unknown as { miniapp?: unknown }).miniapp === "object");
}

// Words that name where a file comes from: a WeChat chat in the
// mini-program, the phone's files in the app (the same step either way).
export const wording = (miniProgram: string, app: string) => (inApp() ? app : miniProgram);

// The permission settings: the mini-program's (wx.openSetting) or, in the
// app, the phone's settings for this app (wx.openAppAuthorizeSetting).
export function openPermissionSettings() {
  const open = inApp() ? wx.openAppAuthorizeSetting : undefined;
  if (open) open({});
  else wx.openSetting({});
}

// The login and phone-code source the server records for this client.
export const clientSource = () => (inApp() ? "app" : "miniprogram");

type ChosenFile = { path: string; name: string; size: number };
type Chosen = { tempFiles: ChosenFile[] };
type MiniappFiles = { chooseFile?(o: { allowsMultipleSelection?: boolean; success?(r: Chosen): void; fail?(e: unknown): void }): unknown };

// A file the user picks: in the mini-program from a chat (wx.chooseMessageFile),
// in the app from the phone (wx.miniapp.chooseFile, which cannot filter by
// type, so a file of another kind is refused here as the chat picker would).
export async function chooseFile(o: { extension: string[]; type?: "file" | "all" }): Promise<{ tempFiles: ChosenFile[] }> {
  if (!inApp()) return wx.chooseMessageFile({ count: 1, type: o.type || "file", extension: o.extension });
  const miniapp = (wx as unknown as { miniapp?: MiniappFiles }).miniapp;
  if (!miniapp?.chooseFile) throw new Error("当前版本暂不支持选择文件，请更新 App");
  // Documented with success / fail callbacks; a promise it may also return is ignored.
  const res = await new Promise<Chosen>((success, fail) => void miniapp.chooseFile!({ allowsMultipleSelection: false, success, fail }));
  const f = res?.tempFiles?.[0];
  if (!f) throw { errMsg: "chooseFile:fail cancel" };
  const ext = (f.name.split(".").pop() || "").toLowerCase();
  if (!o.extension.includes(ext)) throw new Error("请选择 " + o.extension.map((e) => e.toUpperCase()).join("、") + " 文件");
  return { tempFiles: [f] };
}
