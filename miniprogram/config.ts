export function productionConnected() {
  try {
    const info = wx.getAccountInfoSync().miniProgram;
    return info.envVersion === "release" || /^1\./.test(info.version || "");
  } catch {
    return false;
  }
}

export const API_BASE = productionConnected()
  ? "https://mbygkj.com"
  : "http://106.15.92.153:8088";
