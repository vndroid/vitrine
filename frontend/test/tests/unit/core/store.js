import scar from 'scar';
import store from '../../../../src/js/lib/core/store.js';

const {test, assert} = scar;

test('core.store persists preferences', () => {
    const ls = global.window.localStorage;
    ls.clear();
    ls.setItem('_vitrine', JSON.stringify({view: {mode: 'grid', size: 40}}));

    assert.deep_equal(store.get('view'), {mode: 'grid', size: 40});

    store.put('sort', {column: 1});
    assert.deep_equal(JSON.parse(ls.getItem('_vitrine')).sort, {column: 1});
    ls.clear();
});

test('core.store ignores broken data', () => {
    const ls = global.window.localStorage;
    ls.clear();
    ls.setItem('_vitrine', '{broken');
    assert.equal(store.get('view'), undefined);
    store.put('x', 1);
    assert.equal(store.get('x'), 1);
    ls.clear();
});

const day = 24 * 60 * 60 * 1000;
const read = () => JSON.parse(global.window.localStorage.getItem('_vitrine'));
let pages = 0;
// the store of a page that is opened with this in the storage
const openPage = async obj => {
    const ls = global.window.localStorage;
    ls.clear();
    if (obj) {
        ls.setItem('_vitrine', JSON.stringify(obj));
    }
    pages += 1;
    return (await import(`../../../../src/js/lib/core/store.js?page=${pages}`)).default;
};
const isAbout = (time, expected) => Math.abs(time - expected) < 5000;

test('core.store forgets a setting 30 days after its last change', async () => {
    const now = Date.now();
    const page = await openPage({
        view: {mode: 'grid'}, sort: {column: 1}, tree: false,
        until: {view: now + day, sort: now - 1, tree: now + 90 * day, gone: now + day}
    });
    assert.deepEqual(page.get('view'), {mode: 'grid'});
    assert.equal(page.get('sort'), undefined);
    assert.equal(page.get('tree'), false);
    const {until} = read();
    assert.deepEqual(Object.keys(until), ['view', 'tree']);
    assert.equal(until.view, now + day);
    assert.equal(isAbout(until.tree, now + 30 * day), true, 'the clock was wrong');
    global.window.localStorage.clear();
});

test('core.store counts from the last change', async () => {
    const now = Date.now();
    const page = await openPage({view: {mode: 'grid'}, until: {view: now + day}});
    page.put('view', {mode: 'grid'});
    assert.equal(read().until.view, now + day, 'the same as before');
    page.put('view', {mode: 'icons'});
    assert.equal(isAbout(read().until.view, now + 30 * day), true);
    page.put('tree', true);
    assert.equal(isAbout(read().until.tree, now + 30 * day), true);
    page.put('tree', undefined);
    assert.deepEqual(Object.keys(read()), ['view', 'until']);
    assert.deepEqual(Object.keys(read().until), ['view']);
    global.window.localStorage.clear();
});

test('core.store keeps the settings of older versions', async () => {
    const now = Date.now();
    for (const until of [undefined, null, 7, [], {}]) {
        const page = await openPage({view: {mode: 'grid'}, colorScheme: 'dark', until});
        assert.equal(page.get('colorScheme'), 'dark');
        assert.equal(isAbout(read().until.view, now + 30 * day), true);
    }
    await openPage(null);
    assert.equal(read(), null, 'nothing to store');
});
