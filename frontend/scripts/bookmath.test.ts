// node scripts/bookmath.test.ts  (Node ≥ 23 runs TypeScript directly)
import assert from "node:assert/strict";
import { bookOffset, chapterAt, chapterLength, fmtLength, fmtSpeed, fraction } from "../src/lib/bookmath.ts";

const d = [100, 50, 200];
assert.equal(bookOffset(d, 0, 0), 0);
assert.equal(bookOffset(d, 1, 25), 125);
assert.equal(bookOffset(d, 2, 200), 350);
assert.equal(bookOffset(d, 1, -3), 100);

const ch = (filePos: number, start: number, length = 0) => ({ title: "", filePos, start, length, offset: 0 });
const chapters = [ch(0, 0, 60), ch(0, 60, 40), ch(1, 0, 50), ch(2, 0, 120), ch(2, 120, 80)];
const cases: [number, number, number][] = [[0, 0, 0], [0, 59.7, 0], [0, 59.9, 1], [0, 60, 1], [1, 10, 2], [2, 119.7, 3], [2, 120, 4], [2, 999, 4]];
for (const [f, p, want] of cases) assert.equal(chapterAt(chapters, f, p), want, `chapterAt(${f}, ${p})`);
assert.equal(chapterAt([], 0, 0), -1);

assert.equal(chapterLength(chapters, 0, d), 60);
assert.equal(chapterLength(chapters, 1, d), 40); // runs to the end of file 0
assert.equal(chapterLength(chapters, 4, d), 80);
assert.equal(chapterLength([ch(0, 30)], 0, [100]), 70); // unknown length: rest of the file
assert.equal(chapterLength(chapters, 9, d), 0);

assert.equal(fmtLength(0), "0 m");
assert.equal(fmtLength(30), "under a minute");
assert.equal(fmtLength(42 * 60 + 5), "42 m");
assert.equal(fmtLength(10 * 3600 + 5 * 60), "10 h 5 m");
assert.equal(fraction(50, 200), 0.25);
assert.equal(fraction(500, 200), 1);
assert.equal(fraction(5, 0), 0);
assert.equal(fmtSpeed(1.25), "1.25×");
assert.equal(fmtSpeed(2), "2×");
assert.equal(fmtSpeed(1.1), "1.1×");
console.log("bookmath ok");

{
  const { sortBooks } = await import("../src/lib/bookmath.ts");
  const bk = (title: string, author: string, addedAt: number, updatedAt: number) => ({ title, author, addedAt, progress: { updatedAt } });
  const books = [
    bk("Book 10", "Zed", 3, 0),
    bk("book 2", "", 1, 50),
    bk("Alpha", "amy", 2, 20),
    bk("Beta", "Amy", 4, 0),
  ];
  const titles = (by: Parameters<typeof sortBooks>[1]) => sortBooks(books, by).map((b) => b.title).join(",");
  assert.equal(titles("title"), "Alpha,Beta,book 2,Book 10"); // natural, case-insensitive
  assert.equal(titles("author"), "Alpha,Beta,Book 10,book 2"); // amy/Amy together, no author last
  assert.equal(titles("recent"), "book 2,Alpha,Beta,Book 10"); // never played last, by title
  assert.equal(titles("added"), "Beta,Book 10,Alpha,book 2");
  assert.equal(books[0].title, "Book 10", "input untouched");
  console.log("sortBooks ok");
}
