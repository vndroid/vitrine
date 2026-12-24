import fs from 'node:fs';
import {URL} from 'node:url';
import scar from 'scar';

const {test, assert} = scar;
const source = fs.readFileSync(new URL('../../../src/css/lib/colors.less', import.meta.url), 'utf8');
const find = (text, re) => [...text.matchAll(re)].map(match => match[1]).join('\n');
const scheme = name => source.split(`.${name}-colors() {`)[1].split('\n}')[0];

// a name that is missing in one of them would only be noticed in that scheme
test('colors.less has the same names for the light and the dark scheme', () => {
    const names = find(scheme('light'), /(--[\w-]+):/g);
    assert.ok(names.includes('--col-text\n'));
    assert.equal(find(scheme('dark'), /(--[\w-]+):/g), names);
    assert.equal(find(source, /^@[\w-]+: var\((--[\w-]+)\);$/gm), names);
});
