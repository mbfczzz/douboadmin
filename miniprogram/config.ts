// Committed builds fail closed to production. A 0.x test upload temporarily
// switches this constant to false, uploads from the main project, then restores it.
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
