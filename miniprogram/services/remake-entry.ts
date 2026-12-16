import { uid } from "./ids";
import { sessionUserId } from "./session";
import { mention, normalizeRefs } from "../utils/agent-plan";
import type { Asset, Row } from "./types";

export type Candidate = Row<Asset> & { label: string };
export type RemakeEntry = {
  project?: string;
  video?: Candidate;
  link: string;
  pictures: Candidate[];
  note: string;
};

// One navigation at a time. Neither signed asset URLs nor the user's draft
// belong in a page URL, local storage, or the next account's project.
let pending: { key: string; owner: string; entry: RemakeEntry } | undefined;

export function passRemake(entry: RemakeEntry, key = uid()) {
  pending = { key, owner: sessionUserId(), entry };
  return key;
}

export function takeRemake(key: string) {
  if (!pending || pending.key !== key) return;
  const { owner, entry } = pending;
  pending = undefined;
  if (owner === sessionUserId()) return entry;
}

// Project IDs drive the mapping. The actual remake sends exactly one
// video and numbers its images in subject order, not attachment order.
export function remakeNote(entry: RemakeEntry | undefined, pictures: string[]) {
  if (!entry?.note) return { text: "", missing: "" };
  let missing = "";
  const text = normalizeRefs(entry.note).replace(mention, (whole, at, kind: string, n: string, unit = "") => {
    if (!at && unit) return whole;
    const label = kind + n;
    if (kind === "视频" && entry.video?.label === label) return "@视频1" + unit;
    const pic = entry.pictures.find((p) => p.label === label);
    const index = pic ? pictures.indexOf(pic.id) : -1;
    if (index >= 0) return "@图片" + (index + 1) + unit;
    missing = missing || label;
    return label;
  });
  return { text, missing };
}
