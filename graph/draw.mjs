// Reads imports as printed by "goda graph -type edges" from stdin and writes an SVG to stdout.
import { readFileSync } from 'node:fs';
import { Graphviz } from '@hpcc-js/wasm-graphviz';

const sourceRoot = 'github.com/mr-flannery/go-recipe-book/src';

// They are used almost everywhere or have no role in the architecture, so they would only add clutter.
const hidden = ['', 'config', 'db', 'frontend', 'logging', 'markdown', 'utils'];

const groups = [
  { label: 'HTTP', color: '#cfdff5', contains: name => ['auth', 'handlers', 'middleware', 'templates'].includes(name) },
  { label: 'Outside world: database, mail, LLM, web', color: '#f6dcb8', contains: name => name.startsWith('adapters/') },
  { label: 'Business logic', color: '#cfe8cf', isDomain: true, contains: name => ['accounts', 'domain', 'extraction', 'recipes'].includes(name) },
  { label: 'Other', color: '#eeeeee', contains: () => true },
];
const groupOf = name => groups.find(group => group.contains(name));

const imports = readFileSync(0, 'utf8')
  .split('\n')
  .filter(line => line.trim())
  .map(line => line.trim().split(/\s+/).map(path => path.replace(sourceRoot, '').replace(/^\//, '')))
  .filter(names => !names.some(name => hidden.includes(name)));
const names = [...new Set(imports.flat())].sort();
if (names.length === 0) {
  throw new Error('found no imports to draw');
}

const clusters = groups.map((group, i) => {
  const members = names.filter(name => groupOf(name) === group);
  return members.length === 0 ? '' : `subgraph cluster_${i} {
    label="${group.label}"; fontsize=14; color="#aaaaaa"; style=rounded;
    ${members.map(name => `"${name}" [fillcolor="${group.color}"];`).join('\n    ')}
  }`;
});
const arrows = imports.map(([from, to]) => {
  const breaksArchitecture = groupOf(from).isDomain && !groupOf(to).isDomain;
  return `"${from}" -> "${to}"${breaksArchitecture ? ' [color="#d02020", penwidth=2.5]' : ''};`;
});

const graphviz = await Graphviz.load();
process.stdout.write(graphviz.dot(`digraph {
  fontname="Helvetica";
  node [shape=box, style="filled,rounded", fontname="Helvetica"];
  edge [color="#555555"];
  ${clusters.join('\n  ')}
  ${arrows.join('\n  ')}
}`));
