const PRODUCTION_CANDIDATE = true;

export function productionConnected() {
  try {
    return PRODUCTION_CANDIDATE ||
      wx.getAccountInfoSync().miniProgram.envVersion === "release";
  } catch {
    return PRODUCTION_CANDIDATE;
  }
}

export const API_BASE = productionConnected()
  ? "https://mbygkj.com"
  : "http://106.15.92.153:8088";
