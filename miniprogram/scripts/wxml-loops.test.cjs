const { test } = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

test("a loop inside another never takes over the outer row's index or item", async () => {
  const { nestedLoopErrors } = await import("./wxml-loops.mjs");
  assert.deepEqual(nestedLoopErrors(process.cwd()), []);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "loops-"));
  const lines = (sides, row) => `<!-- {{index}} -->\n<view wx:for="{{lines}}" wx:key="index">\n  <text>{{index+1}}</text>\n  <view wx:for="{{item.sides}}" ${sides}>\n    <view ${row} bindtap="edge" />\n  </view>\n</view>\n`;
  const found = (text) => {
    fs.writeFileSync(path.join(dir, "a.wxml"), text);
    return nestedLoopErrors(dir).map((e) => e.split(" is ")[0]);
  };
  try {
    const row = 'data-index="{{index}}" data-side="{{s.key}}"';
    assert.deepEqual(found(lines('wx:for-item="s"', row)), ['a.wxml:5: "index"']);
    assert.deepEqual(found(lines('wx:for-item="s" wx:for-index="k"', row)), []);
    assert.deepEqual(found(lines("", 'data-id="{{item.id}}"')), ['a.wxml:5: "item"']);
    assert.deepEqual(found(lines("", 'data-id="{{line.item}}" data-kind="{{\'index\'}}"')), [], "a field or a word of that name is not the loop's");
    assert.deepEqual(found('<view wx:for="{{a}}">{{index}}</view>\n<view wx:for="{{b}}">{{index}}</view>'), [], "one after the other");
    fs.writeFileSync(path.join(dir, "part.wxml"), '<view wx:for="{{item.cards}}" data-id="{{item.id}}" />');
    assert.deepEqual(found('<view wx:for="{{messages}}"><include src="part.wxml" /></view>'), ['part.wxml:1: "item"'], "an included file stands in the loop around it");
  } finally {
    fs.rmSync(dir, { recursive: true });
  }
});
