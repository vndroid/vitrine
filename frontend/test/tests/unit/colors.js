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

const parse = color => {
    if (color.startsWith('#')) {
        return [1, 3, 5].map(i => parseInt(color.slice(i, i + 2), 16)).concat(1);
    }
    return color.match(/[\d.]+/g).map(Number);
};

const over = (color, back) => {
    const [r, g, b, a] = parse(color);
    return [r, g, b].map((x, i) => x * a + parse(back)[i] * (1 - a));
};

const luminance = rgb => {
    const [r, g, b] = rgb.map(x => x / 255).map(x => x <= 0.04045 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4);
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};

const contrast = (color, back) => {
    const [a, b] = [luminance(over(color, back)), luminance(over(back, back))];
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
};

test('texts have the contrast of WCAG AA in both schemes', () => {
    const pairs = [
        ['text', 'back', 4.5], ['text-secondary', 'back-panel', 4.5], ['text-disabled', 'back-panel', 4.5],
        ['text-hover', 'back-panel', 4.5], ['text-selected', 'back-selected', 4.5], ['text-hint', 'back', 3],
        ['okay', 'back-panel', 4.5], ['error', 'back-panel', 4.5], ['link', 'back', 4.5],
        ['fallback-text', 'back', 4.5], ['txt-link', 'back-popup', 4.5], ['txt-code', 'txt-back-code', 4.5],
        ['range-back', 'back-panel', 3], ['focus', 'back-selected', 3]
    ];
    ['light', 'dark'].forEach(name => {
        const block = scheme(name);
        const color = key => new RegExp(`--col-${key}: ([^;]+);`).exec(block)[1];
        pairs.forEach(([front, back, least]) => {
            const value = contrast(color(front), color(back));
            assert.ok(value >= least, `${name}: ${front} on ${back} is ${value.toFixed(2)}`);
        });
        ['back-check', 'back-button', 'back-tip'].forEach(back => {
            assert.ok(contrast('#ffffff', color(back)) >= 4.5, `${name}: white on ${back}`);
        });
        const titles = Number((/--opacity-header: ([\d.]+)/).exec(block)[1]);
        const [r, g, b, a] = parse(color('text'));
        assert.ok(contrast(`rgba(${r},${g},${b},${a * titles})`, color('back')) >= 4.5, `${name}: column titles`);
    });
});
