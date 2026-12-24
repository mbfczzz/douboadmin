// The slider's last stop, in tenths of a second: inside the video for any
// length (11.1 s → 110), where a still can be read.
export const lastTick = (seconds: number) => Math.max(1, Math.ceil(seconds * 10 - 1e-6) - 1);
export const lastMoment = (seconds: number) => lastTick(seconds) / 10;

// How the next video begins; what happens in it is written on after this.
export const goOn = "以@图片1为首帧，从画面当前的姿势、位置、朝向和光线接着往下演。\n";
