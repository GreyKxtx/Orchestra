// What a model writes in an answer and the chat showed as typed: tables,
// small headings, quotes, lists inside lists. And, for each of them, that the
// text inside is still text: no tag and no address of the model's own.
import { strict as assert } from "node:assert";
import { test } from "node:test";
import { renderAll } from "../testing/markdown";

const render = (...lines: string[]): string => renderAll([lines.join("\n")])[0];

/** The structure alone: classes are the stylesheet's business. */
const shape = (...lines: string[]): string => render(...lines).replace(/ class="[^"]*"/g, "");

test("headings go down to the sixth level", () => {
  assert.equal(
    shape("# a", "## b", "### c", "#### d", "##### e", "###### f"),
    "<h1>a</h1><h2>b</h2><h3>c</h3><h4>d</h4><h5>e</h5><h6>f</h6>"
  );
  assert.equal(shape("####### g"), "<p>####### g</p>", "seven is not a heading");
  assert.equal(shape("#### Title ####"), "<h4>Title</h4>");
  assert.equal(shape("#### C#"), "<h4>C#</h4>");
  assert.equal(shape("text", "#### d", "more"), "<p>text</p><h4>d</h4><p>more</p>");
});

test("a table is a table", () => {
  assert.equal(
    shape("| Name | Size |", "|------|-----:|", "| a | 1 |", "| b | 2 |"),
    "<div><table><thead><tr><th>Name</th><th>Size</th></tr></thead>" +
      "<tbody><tr><td>a</td><td>1</td></tr><tr><td>b</td><td>2</td></tr></tbody></table></div>"
  );
  // Without the outer pipes, right under a sentence, and with a sentence after.
  assert.equal(
    shape("Sizes:", "a | b", "--- | ---", "1 | 2", "That is all."),
    "<p>Sizes:</p><div><table><thead><tr><th>a</th><th>b</th></tr></thead>" +
      "<tbody><tr><td>1</td><td>2</td></tr></tbody></table></div><p>That is all.</p>"
  );
});

test("a table's columns are aligned by class: the page's policy refuses inline styles", () => {
  const html = render("| l | c | r | n |", "|:--|:-:|--:|---|", "| 1 | 2 | 3 | 4 |");
  assert.ok(!/style=/.test(html), html);
  assert.ok(/<td class="md-center">2</.test(html), html);
  assert.ok(/<td class="md-right">3</.test(html), html);
  assert.ok(/<td>4</.test(html), html);
});

test("a pipe that is part of a cell does not split it", () => {
  const html = shape("| op | means |", "|---|---|", "| `a | b` | or |", "| `x \\| y` | or |", "| a \\| b | or |");
  assert.ok(html.includes("<td><code>a | b</code></td><td>or</td>"), html);
  assert.ok(html.includes("<td><code>x | y</code></td><td>or</td>"), html);
  assert.ok(html.includes("<td>a | b</td><td>or</td>"), html);
});

test("a row of another length loses nothing", () => {
  const html = shape("| a | b |", "|---|---|", "| 1 |", "| 1 | 2 | 3 |");
  assert.ok(html.includes("<tr><td>1</td><td></td></tr>"), html);
  assert.ok(html.includes("<tr><td>1</td><td>2</td><td>3</td></tr>"), html);
});

test("lines with pipes that are no table stay text", () => {
  assert.equal(shape("a | b"), "<p>a | b</p>");
  assert.equal(shape("a | b", "c | d"), "<p>a | b c | d</p>");
  assert.equal(shape("a | b", "---"), "<p>a | b</p><hr>");
  assert.equal(shape("a | b | c", "---|---"), "<p>a | b | c ---|---</p>");
});

test("a quote is a quote, with whatever it holds", () => {
  assert.equal(shape("> a", "> b", "", "c"), "<blockquote><p>a b</p></blockquote><p>c</p>");
  assert.equal(shape("> a", ">", "> - x", "> - y"), "<blockquote><p>a</p><ul><li>x</li><li>y</li></ul></blockquote>");
  assert.equal(shape("> a", "> > b"), "<blockquote><p>a</p><blockquote><p>b</p></blockquote></blockquote>");
  assert.equal(shape("> ```", "> x > y", "> ```"), "<blockquote><pre><code>x &gt; y</code></pre></blockquote>");
});

test("a comparison at the start of a line is not a quote", () => {
  assert.equal(shape("- >= 1.20", "- <= 2"), "<ul><li>&gt;= 1.20</li><li>&lt;= 2</li></ul>");
});

test("a list inside a list stays inside it", () => {
  assert.equal(
    shape("- a", "  - b", "    - c", "  - d", "- e"),
    "<ul><li>a<ul><li>b<ul><li>c</li></ul></li><li>d</li></ul></li><li>e</li></ul>"
  );
  assert.equal(shape("- a", "\t- b", "\t\t- c"), "<ul><li>a<ul><li>b<ul><li>c</li></ul></li></ul></li></ul>");
  assert.equal(shape(" - a", " - b"), "<ul><li>a</li><li>b</li></ul>");
});

// The common shape of an answer: steps with details under each. Every step
// used to start a list of its own, so all of them were number 1.
test("numbered steps keep their numbers around what is written under them", () => {
  const want = "<ol><li>one<ul><li>x</li><li>y</li></ul></li><li>two<ul><li>z</li></ul></li><li>three</li></ol>";
  for (const pad of ["  ", "   ", "    ", "\t"]) {
    assert.equal(shape("1. one", `${pad}- x`, `${pad}- y`, "2. two", `${pad}- z`, "3. three"), want, JSON.stringify(pad));
  }
  assert.equal(shape("1. one", "", "2. two", "", "3. three"), "<ol><li>one</li><li>two</li><li>three</li></ol>");
  assert.equal(shape("1) one", "2) two"), "<ol><li>one</li><li>two</li></ol>");
});

test("numbered steps with something between them go on counting", () => {
  assert.equal(
    shape("1. one", "", "```", "x", "```", "", "2. two", "", "text", "", "3. three"),
    '<ol><li>one</li></ol><pre><code>x</code></pre><ol start="2"><li>two</li></ol><p>text</p><ol start="3"><li>three</li></ol>'
  );
});

test("a list item holds its own code, paragraphs and wrapped lines", () => {
  assert.equal(
    shape("1. run", "   ```sh", "   - not a list", "", "     indented", "   ```", "2. done"),
    "<ol><li>run<pre><code>- not a list\n\n  indented</code></pre></li><li>done</li></ol>"
  );
  assert.equal(shape("- a", "  goes on", "- b"), "<ul><li>a goes on</li><li>b</li></ul>");
  assert.equal(shape("- a", "", "  second", "- b"), "<ul><li><p>a</p><p>second</p></li><li>b</li></ul>");
  // The code of a block the model indented only half way.
  assert.equal(shape("1. run", "   ```", "x", "   ```", "2. done"), "<ol><li>run<pre><code>x</code></pre></li><li>done</li></ol>");
});

test("a number that ends a sentence is not an empty list", () => {
  assert.equal(shape("42."), "<p>42.</p>");
  assert.equal(shape("-"), "<p>-</p>");
});

test("a fence closes on a line of its own kind and length", () => {
  assert.equal(shape("````", "```", "x", "```", "````", "after"), "<pre><code>```\nx\n```</code></pre><p>after</p>");
  assert.equal(shape("~~~", "x", "~~~", "after"), "<pre><code>x</code></pre><p>after</p>");
  assert.equal(shape("```x``` is inline", "after"), "<p><code>x</code> is inline after</p>");
});

test("what is inside a code span is not read as markdown", () => {
  assert.equal(shape("`*.go` and `*.ts`"), "<p><code>*.go</code> and <code>*.ts</code></p>");
  assert.equal(shape("`**x**` `[a](https://e.com)`"), "<p><code>**x**</code> <code>[a](https://e.com)</code></p>");
  assert.equal(shape("``a ` b``"), "<p><code>a ` b</code></p>");
});

test("bold and italic work around code and links, and a product is not italic", () => {
  assert.equal(shape("**run `x`**"), "<p><strong>run <code>x</code></strong></p>");
  assert.equal(
    shape("**[a *b*](https://e.com/*x*)**"),
    '<p><strong><a href="https://e.com/*x*" target="_blank" rel="noopener noreferrer">a <em>b</em></a></strong></p>'
  );
  assert.equal(shape("2 * 3 * 4"), "<p>2 * 3 * 4</p>");
});

test("the text of every new block is escaped, and its links are checked", () => {
  const bad = `<img src=x onerror="alert(1)">`;
  const link = "[go](javascript:alert(1))";
  const inputs = [
    `#### ${bad} ${link}`,
    `> ${bad} ${link}`,
    `- a\n  - ${bad} ${link}`,
    `1. a\n   1. ${bad} ${link}`,
    `| ${bad} | ${link} |\n|---|---|\n| ${bad} | ${link} |`,
    `| \`${bad}\` | b |\n|:-:|---|\n| [x](https://a"onclick="alert(1)) | \`${link}\` |`,
    `> \`\`\`\n> ${bad}\n> \`\`\``,
    `[\`${bad}\`](https://e.com/"onclick="x)`,
    `[a](\`javascript:alert(1)\`)`,
    `[a](data:text/html,${"x"})`,
  ];
  for (const [i, html] of renderAll(inputs).entries()) {
    assert.ok(!html.includes("<img"), html);
    assert.ok(!/href="(?!https:)/.test(html), html);
    assert.ok(!/"\s*on\w+="/.test(html), html);
    assert.ok(i >= 8 || html.includes("alert(1)") || html.includes("onclick="), `text lost: ${html}`);
  }
});

test("characters the renderer uses for itself do not reach its bookkeeping", () => {
  const html = render("`a` \u00000\u0000 b", "", "| \u0000 | `x|y` |", "|---|---|", "| 1 | 2 |");
  assert.equal(html.match(/<code/g)?.length, 2, html);
  assert.ok(!html.includes("\u0000"), JSON.stringify(html));
});

test("a very deep or very long answer does not stop the page", () => {
  const n = 20_000;
  renderAll([
    ">".repeat(n),
    "> ".repeat(n) + "x",
    "- ".repeat(n) + "x",
    Array.from({ length: 400 }, (_, i) => " ".repeat(i * 2) + "- x").join("\n"),
    "[".repeat(n),
    "[a](".repeat(n / 4),
    "`".repeat(n),
    "*".repeat(n),
    "**a ".repeat(n / 4),
    "|".repeat(n) + "\n" + "|-".repeat(n / 2),
    " ".repeat(n) + "x",
    "# " + "#".repeat(n) + "x",
    "- ".repeat(n / 2) + "\n" + "- - - ".repeat(n / 6) + "x",
    "| a | b |\n|---|---|\n" + "| 1 | 2 |\n".repeat(3000),
    "> a\n".repeat(5000),
    "- a\n".repeat(5000),
  ]);
});
