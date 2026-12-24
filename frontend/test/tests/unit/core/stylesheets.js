import {JSDOM} from 'jsdom';
import scar from 'scar';

const {test, assert} = scar;
const other = '<link rel="stylesheet" href="https://fonts.example/css" media="print" data-media="all">';
const own = '<link rel="stylesheet" href="/_vitrine/public/ext/own.css">';

// loads the module in a new page with these tags in its head: fonts are the
// ones its stylesheets define, loading is what the browser answers for them
let count = 0;
const load = async (head, {fonts = [], loading = Promise.resolve([])} = {}) => {
    const {window: win} = new JSDOM(`<head>${head}</head><body style="font-family: Ubuntu, sans-serif"></body>`);
    const requested = [];
    win.document.fonts = Object.assign(new Set(fonts), {
        load: font => {
            requested.push(font);
            return loading;
        }
    });
    const saved = global.window;
    global.window = win;
    const {default: stylesheets} = await import(`../../../../src/js/lib/core/stylesheets.js?${count += 1}`);
    global.window = saved;

    const state = {ready: false};
    const links = [...win.document.querySelectorAll('link')];
    const fire = (link, type) => link.dispatchEvent(new win.Event(type));
    const started = Date.now();
    const ready = stylesheets.ready().then(() => {
        state.ready = true;
        state.time = Date.now() - started;
    });
    return {state, links, fire, ready, requested};
};
const turn = () => new Promise(resolve => setTimeout(resolve, 5));

test('core.stylesheets starts at once without stylesheets of other servers', async () => {
    const {links, ready, state, requested} = await load(own);
    await ready;
    assert.ok(state.time < 100);
    assert.equal(links[0].media, '');
    assert.deep_equal(requested, ['16px Ubuntu, sans-serif', 'bold 16px Ubuntu, sans-serif']);
});

test('core.stylesheets applies them when they are loaded', async () => {
    const {links, fire, ready, state} = await load(other + own + other);
    await turn();
    assert.deep_equal(links.map(link => link.media), ['print', '', 'print']);
    fire(links[0], 'load');
    fire(links[1], 'load');
    assert.deep_equal(links.map(link => link.media), ['all', '', 'print']);
    await turn();
    assert.equal(state.ready, false, 'one is missing');
    fire(links[2], 'error');
    await ready;
    assert.ok(state.time < 100);
    assert.deep_equal(links.map(link => link.media), ['all', '', 'print']);
    assert.equal(links.some(link => link.hasAttribute('data-media')), false);
});

test('core.stylesheets waits for the fonts', async () => {
    let done;
    const {links, fire, ready, state} = await load(other, {loading: new Promise(resolve => {
        done = resolve;
    })});
    fire(links[0], 'load');
    await turn();
    assert.equal(state.ready, false);
    done([]);
    await ready;
    assert.ok(state.time < 100);
});

test('core.stylesheets does not wait long for a server or a font', async () => {
    const never = new Promise(() => {});
    const silent = await load(other);
    const noFonts = await load(other, {loading: never});
    noFonts.fire(noFonts.links[0], 'load');
    await Promise.all([silent.ready, noFonts.ready]);
    [silent, noFonts].forEach(({state}) => assert.ok(state.time > 100 && state.time < 1000, `${state.time} ms`));

    // it still applies when it comes late
    silent.fire(silent.links[0], 'load');
    assert.equal(silent.links[0].media, 'all');
});

test('core.stylesheets starts without a font that fails', async () => {
    const {links, fire, ready, state} = await load(other, {loading: Promise.reject(new Error('no font'))});
    fire(links[0], 'load');
    await ready;
    assert.ok(state.time < 100);
});

test('core.stylesheets shows text while its font is on the way', async () => {
    const fonts = ['auto', 'block', 'swap', 'fallback', 'optional'].map(display => ({display}));
    const {links, fire, ready} = await load(other, {fonts});
    assert.equal(fonts[0].display, 'auto');
    fire(links[0], 'load');
    await ready;
    assert.deep_equal(fonts.map(font => font.display), ['swap', 'block', 'swap', 'fallback', 'optional']);
});
