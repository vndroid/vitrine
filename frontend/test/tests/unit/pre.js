import fs from 'node:fs';
import {URL} from 'node:url';
import vm from 'node:vm';
import scar from 'scar';

const {test, assert} = scar;
const source = fs.readFileSync(new URL('../../../src/js/pre.js', import.meta.url), 'utf8');

// runs pre.js in a fresh realm without the ES2022 built-ins, like an old browser
const oldBrowser = () => {
    const context = vm.createContext({});
    vm.runInContext(`
        delete Array.prototype.at;
        delete String.prototype.at;
        delete Object.hasOwn;
        this.window = this;
        this.document = {documentElement: {}};
        this.XMLHttpRequest = function () {};
    `, context);
    context.console = console;
    vm.runInContext(source, context);
    return context;
};

test('pre.js adds Array.prototype.at, String.prototype.at and Object.hasOwn', () => {
    const ctx = oldBrowser();
    const run = code => vm.runInContext(code, ctx);
    assert.equal(run('[1, 2, 3].at(0)'), 1);
    assert.equal(run('[1, 2, 3].at(-1)'), 3);
    assert.equal(run('[1, 2, 3].at(3)'), undefined);
    assert.equal(run('[1, 2, 3].at(-4)'), undefined);
    assert.equal(run('[1, 2, 3].at(1.7)'), 2);
    assert.equal(run('"abc".at(-1)'), 'c');
    assert.equal(run('Object.hasOwn({a: 1}, "a")'), true);
    assert.equal(run('Object.hasOwn(Object.create({a: 1}), "a")'), false);
    assert.equal(run('Object.keys(Array.prototype).includes("at")'), false, 'not enumerable');
});

test('pre.js keeps native built-ins', () => {
    const context = vm.createContext({});
    vm.runInContext('this.window = this; this.document = {documentElement: {}}; this.XMLHttpRequest = function () {}; this.nativeAt = Array.prototype.at;', context);
    context.console = console;
    vm.runInContext(source, context);
    assert.ok(vm.runInContext('Array.prototype.at === nativeAt', context));
});

// the color scheme of a page that allows some, with this in the storage
const colorScheme = (allowed, stored) => {
    let scheme = allowed.split(' ')[0];
    const context = vm.createContext({
        console,
        XMLHttpRequest: () => {},
        document: {
            documentElement: {setAttribute: (name, value) => {
                assert.equal(name, 'data-color-scheme');
                scheme = value;
            }},
            currentScript: {getAttribute: name => name === 'data-color-schemes' ? allowed : null}
        },
        get localStorage() {
            if (stored instanceof Error) {
                throw stored;
            }
            return {getItem: key => key === '_vitrine' ? stored : null};
        }
    });
    vm.runInContext('this.window = this;', context);
    vm.runInContext(source, context);
    return scheme;
};

test('pre.js applies the color scheme the visitor has chosen', () => {
    ['auto', 'light', 'dark'].forEach(scheme => {
        assert.equal(colorScheme('auto light dark', JSON.stringify({view: {}, colorScheme: scheme})), scheme);
        assert.equal(colorScheme('dark auto light', JSON.stringify({colorScheme: scheme})), scheme);
    });
});

test('pre.js forgets the color scheme when it is too old', () => {
    const stored = until => JSON.stringify({colorScheme: 'dark', until});
    assert.equal(colorScheme('auto dark', stored({colorScheme: Date.now() + 60000})), 'dark');
    assert.equal(colorScheme('auto dark', stored({view: 1})), 'dark');
    assert.equal(colorScheme('auto dark', stored({colorScheme: Date.now() - 1})), 'auto');
});

test('pre.js keeps the default color scheme without a usable choice', () => {
    [null, '', '{', 'null', '[]', '7', '{}', '{"colorScheme":null}', '{"colorScheme":7}', '{"colorScheme":"blue"}',
        '{"colorScheme":""}', '{"colorScheme":"light dark"}', new Error('blocked')].forEach(stored => {
        assert.equal(colorScheme('dark light', stored), 'dark', String(stored));
    });
    // chosen before the config allowed only one
    assert.equal(colorScheme('light', '{"colorScheme":"dark"}'), 'light');
});
