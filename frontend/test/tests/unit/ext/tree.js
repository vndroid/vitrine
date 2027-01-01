import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';
import server from '../../../../src/js/lib/server.js';
import Item from '../../../../src/js/lib/model/item.js';

const {test, assert} = scar;
const doc = global.window.document;
const wait = () => new Promise(resolve => setTimeout(resolve, 5));

// folders without an arrow have no button
const checkKeyboard = async (el, state) => {
    const button = name => el(name).querySelector('.indicator');
    assert.deepEqual(['yes', 'no'].map(name => button(name).getAttribute('role')), ['button', null]);
    assert.equal(button('yes').getAttribute('aria-expanded'), 'true');
    button('yes').focus();
    button('yes').dispatchEvent(new global.window.KeyboardEvent('keydown', {key: 'Enter', bubbles: true}));
    assert.equal(state('yes'), 'closed');
    assert.equal(button('yes').getAttribute('aria-expanded'), 'false');
    const old = doc.activeElement;
    event.pub('location.changed', Item.get('/tree/'));
    await wait();
    assert.ok(!old.isConnected && doc.activeElement.closest('#tree'), 'the tree is new, but keeps the focus');
};

// what a refresh tells about a folder that is open
const checkOpen = async (el, state, folder) => {
    const refresh = async () => {
        event.pub('location.refreshed', Item.get('/tree/'));
        await wait();
    };
    el('yes').querySelector('.indicator').click();
    assert.deepEqual([state('yes'), state('a')], ['open', 'none']);
    Item.get(folder('/tree/yes/', {sub: false}));
    await refresh();
    assert.deepEqual([state('yes'), el('a')], ['none', undefined]);
    Item.get(folder('/tree/yes/', {sub: true}));
    await refresh();
    assert.equal(state('yes'), 'closed');
    el('yes').querySelector('.indicator').click();
    await wait();
    assert.deepEqual([state('yes'), state('a')], ['open', 'none'], 'it is fetched again');
    Item.get(folder('/tree/yes/', {managed: false}));
    await refresh();
    assert.deepEqual([state('yes'), el('a')], ['none', undefined], 'it has a page of its own');
};

// folders that come and go with a refresh
const checkRefresh = async (el, state, folder) => {
    const refresh = async () => {
        event.pub('location.refreshed', Item.get('/tree/'));
        await wait();
    };
    const row = el('no');
    const tree = doc.getElementById('tree');
    await refresh();
    assert.equal(el('no'), row, 'nothing has changed, the rows stay');

    row.querySelector('a').focus();
    tree.scrollTop = 7;
    Item.get(folder('/tree/new/'));
    Item.get(folder('/tree/no/', {sub: true})); // has a subfolder now
    Item.remove('/tree/page/');
    await refresh();
    assert.equal(state('new'), 'unknown');
    assert.equal(state('no'), 'closed');
    assert.equal(el('page'), undefined);
    assert.equal(state('yes'), 'closed', 'as the visitor left it');
    assert.equal(tree.scrollTop, 7);
    assert.ok(el('no') !== row && doc.activeElement === el('no').querySelector('a'), 'the focus stays in its row');
};

test('ext.tree shows an arrow for folders with subfolders', async () => {
    const {tree, rootHref} = settings;
    const {request} = server;
    const folder = (href, more) => ({href, time: 1, size: null, managed: true, fetched: false, ...more});
    const answers = {
        '/tree/yes/': [folder('/tree/yes/', {fetched: true}), folder('/tree/yes/a/', {sub: false}), {href: '/tree/yes/b.txt', time: 1, size: 1}],
        '/tree/maybe/': [folder('/tree/maybe/', {fetched: true}), {href: '/tree/maybe/c.txt', time: 1, size: 1}]
    };
    const requests = [];
    Object.assign(settings, {tree: {enabled: true}, rootHref: '/tree/'});
    server.request = async ({items}) => {
        requests.push(items.href);
        return {items: answers[items.href]};
    };
    doc.body.innerHTML = '<div id="sidebar"></div><div id="mainrow"></div>';
    await import('../../../../src/js/lib/ext/tree.js');

    [
        folder('/tree/', {fetched: true}),
        folder('/tree/yes/', {sub: true}),
        folder('/tree/no/', {sub: false}),
        folder('/tree/maybe/'),
        folder('/tree/page/', {managed: false})
    ].forEach(Item.get);
    Item.get(folder('/tree/no/')); // e.g. a search result
    event.pub('location.changed', Item.get('/tree/'));
    await wait();

    const el = name => [...doc.querySelectorAll('#tree .item')].find(e => e.querySelector('.label').textContent === name);
    const state = name => ['unknown', 'none', 'open', 'closed'].filter(c => el(name).classList.contains(c)).join();
    const click = async name => {
        el(name).querySelector('.indicator').click();
        await wait();
    };
    assert.deepEqual(['yes', 'no', 'maybe', 'page'].map(state), ['closed', 'none', 'unknown', 'none']);

    // the state after each click
    for (const [name, want] of [['no', 'none'], ['page', 'none'], ['yes', 'open'], ['yes', 'closed'], ['yes', 'open'], ['maybe', 'none']]) {
        await click(name);
        assert.equal(state(name), want, name);
    }
    assert.equal(state('a'), 'none');
    await checkKeyboard(el, state);
    assert.deepEqual(requests, ['/tree/yes/', '/tree/maybe/'], 'each folder is fetched once');

    await checkRefresh(el, state, folder);
    await checkOpen(el, state, folder);

    Object.assign(settings, {tree, rootHref});
    server.request = request;
});
