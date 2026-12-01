import { playVideo } from "../../utils/play-video";
import { resetNavigation } from "../../utils/navigation";

// A video shown as its cover with a play mark; a tap plays it on the
// approved plugin's page. `shape` reports the cover's size: a first frame
// has the video's proportions.
Component({
  properties: {
    src: { type: String, value: "" },
    cover: { type: String, value: "" },
    title: { type: String, value: "" },
    fit: { type: String, value: "aspectFit" },
  },
  // Back from the player: the next tap opens it again (the page's own
  // enterPage unlocks the page; this covers a cover outside any page).
  pageLifetimes: {
    show() {
      resetNavigation(this);
    },
  },
  methods: {
    // Locks the page it is on (which unlocks when shown again), so a quick
    // tap on one of the page's own buttons opens nothing more.
    play() {
      const pages = typeof getCurrentPages === "function" ? getCurrentPages() : [];
      playVideo(pages[pages.length - 1] || this, this.data.src, this.data.title);
    },
    loaded(e: WechatMiniprogram.CustomEvent<{ width: number; height: number }>) {
      this.triggerEvent("shape", { width: e.detail.width, height: e.detail.height });
    },
  },
});
