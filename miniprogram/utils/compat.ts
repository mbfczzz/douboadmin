// Older WeChat JS engines can lack flatMap and matchAll even after the
// TypeScript syntax is compiled. Keep these helpers local to their callers.
export function collect<T, R>(items: T[], map: (item: T, index: number) => R[]): R[] {
  const result: R[] = [];
  items.forEach((item, index) => {
    for (const part of map(item, index)) result.push(part);
  });
  return result;
}

export function matches(text: string, pattern: RegExp) {
  const regex = new RegExp(pattern.source, pattern.ignoreCase ? "gi" : "g");
  const list: RegExpExecArray[] = [];
  for (let match = regex.exec(text); match; match = regex.exec(text)) {
    list.push(match);
    if (!match[0]) regex.lastIndex++;
  }
  return list;
}
