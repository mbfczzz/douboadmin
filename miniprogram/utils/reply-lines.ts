import type { ChatMessage } from "../services/types";
import { plainReply } from "./agent-plan";

type Lines = NonNullable<ChatMessage["lines"]>;

// "镜头 1（0–3 秒）：…" or "【开场】…" become a highlighted label and its text,
// so scripts read as shots rather than a wall of prose.
const labelled = [/^\s*((?:镜头|分镜|场景|画面|第)[^：:\n]{0,14})[：:]\s*(.*)$/, /^\s*【([^】]{1,12})】\s*(.*)$/];
const scriptLines = (text: string): Lines => text.split("\n").map((line) => {
  for (const rule of labelled) {
    const m = rule.exec(line);
    if (m) return { label: m[1].trim(), text: m[2] };
  }
  return { label: "", text: line };
});

// A code block is what the user takes away (a prompt, a title): a card where
// it stands, with its name and 复制. Nothing else offers a copy of its own:
// words in quotes are only quoted.
const fence = /```(?:[a-z]+(?=[ \t]*\n))?[ \t]*\n?/i;
const KINDS = "提示词|标题|文案|口播稿?|台词|旁白|脚本|剧本|话题|标签|简介|歌词|大纲|广告语|开场白";
const named = new RegExp(KINDS, "g"), alone = new RegExp(`^[\\s·\\d.、]*((?:${KINDS})\\s*[\\d一二三四五六]?)[\\s：:]*$`);
// The one kind of words these speak of; of several, none is meant for sure.
function sole(text: string) {
  const kinds: string[] = text.match(named) || [""];
  return kinds.every((k) => k === kinds[0]) ? kinds[0] : "";
}

export function replyLines(text: string, asked: string): Lines {
  const lines: Lines = [];
  let name = "";
  text.split(fence).forEach((part, i) => {
    const words = i % 2 ? part.trim() : plainReply(part);
    if (!words) return;
    if (i % 2 === 0) return void lines.push(...scriptLines(words));
    // Called what the line above calls it; a line that says no more than that is the card's title.
    const last = lines[lines.length - 1], above = last && !last.take ? last.label + last.text : "", title = alone.exec(above);
    if (title) lines.pop();
    if (above || !name) name = title ? title[1] : sole(above) || sole(asked) || "正文";
    lines.push({ label: name, text: words, take: words.length > 40 || words.indexOf("\n") >= 0 ? "tall" : "row" });
  });
  return lines;
}
