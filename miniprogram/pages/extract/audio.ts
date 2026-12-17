import { chooseFile } from "../../services/platform";
import { upload, error, cancelled, checkUploadSize, request } from "../../utils/api";

// 音频提取: an MP3 or WAV sent in a chat (the phone's own audio cannot be
// picked) is uploaded and heard by the server's 语音识别 (POST
// /extract/audio, asked again every few seconds until done).
type Result = { title: string; author: string; text: string };
type Page = {
  data: { busy: boolean; working: string };
  destroyed?: boolean;
  revision: number;
  setData(data: Record<string, unknown>): void;
};

const WAIT_MS = 3000, GIVE_UP_MS = 5 * 60 * 1000;
// A file already uploaded (its name and size → asset; a chat file's temp
// path changes each time it is chosen): choosing it again waits for the
// same recognition instead of sending it once more.
const uploaded = new Map<string, string>();
const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
export const AUDIO = /\.(mp3|wav)$/i;

export async function chooseChatAudio() {
  const r = await chooseFile({ extension: ["mp3", "wav"] });
  const f = r.tempFiles[0];
  if (!AUDIO.test(f.name)) throw new Error("请选择 MP3 或 WAV 音频");
  checkUploadSize(f.size, false);
  return { path: f.path, name: f.name, size: f.size };
}

// The words of an uploaded or chosen audio file, shown under its row.
export async function hearAudio(page: Page, key: string, file: { path: string; name?: string; size?: number }) {
  const same = file.name && file.size ? file.name + ":" + file.size : file.path;
  const revision = ++page.revision;
  const alive = () => !page.destroyed && revision === page.revision;
  page.setData({ busy: true, working: key, video: null, resultKey: "" });
  try {
    const id = uploaded.get(same) || (await upload(file.path)).id;
    uploaded.set(same, id);
    const started = Date.now();
    for (;;) {
      if (!alive()) return;
      const r = await request<{ status: string; text?: string }>("/extract/audio", "POST", { assetId: id });
      if (!alive()) return;
      if (r.status === "done") {
        const result: Result = { title: "音频中的文案", author: "", text: (r.text || "").trim() || "音频中没有识别到说话内容" };
        page.setData({ video: result, resultKey: key });
        void request("/features/extract/use", "POST").catch(() => undefined); // 功能使用
        return;
      }
      if (Date.now() - started > GIVE_UP_MS) throw new Error("音频较长，还在识别；稍后再选同一个文件，会接着等结果");
      await sleep(WAIT_MS);
    }
  } catch (e) {
    if (alive() && !cancelled(e)) error(e);
  } finally {
    if (alive()) page.setData({ busy: false, working: "" });
  }
}
