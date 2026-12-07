// One device per account: a session ended by a sign-in on another device
// is said once, by whichever request learns it first (pages that only load
// data would otherwise sign out without a word).
let told = "";

export function sessionReplaced(token: string, message?: string) {
  if (!token || told === token) return;
  told = token;
  wx.showToast({ title: message || "账号已在其他设备登录，请重新登录", icon: "none", duration: 3000 });
}
