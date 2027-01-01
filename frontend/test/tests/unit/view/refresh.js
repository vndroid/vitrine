import scar from 'scar';
import event from '../../../../src/js/lib/core/event.js';
import server from '../../../../src/js/lib/server.js';
import Item from '../../../../src/js/lib/model/item.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');
const {default: view} = await import('../../../../src/js/lib/view/view.js');

const content = base.$content[0];
const rows = () => [...content.querySelectorAll('.item')];
const row = label => rows().find(el => el._item.label === label);
const labels = () => rows().map(el => el._item.label).sort().join();
const textOf = (label, name) => row(label).querySelector('.' + name).textContent;
const shown = id => {
    const el = content.querySelector('#' + id);
    return el.classList.contains('hidden') ? '' : el.className;
};
const get = (href, more) => Item.get({href, time: 1, size: 1, ...more});
const wait = (ms = 20) => new Promise(resolve => setTimeout(resolve, ms));

let updated = [];
event.sub('view.items.updated', items => {
    updated = items.map(item => item.label);
});

// a folder that is shown, and what a refresh of it changes
const withFolder = (path, names, fn) => {
    doc.body.replaceChildren(base.$mainrow[0]);
    names.forEach(name => get(path + name));
    const folder = Item.get(path);
    folder.parent = null; // no row for it
    view.setLocation(folder);
    const refresh = () => {
        updated = [];
        event.pub('location.refreshed', folder);
        return updated.join();
    };
    return Promise.resolve(fn(folder, refresh)).finally(() => Item.remove(path));
};

test('view shows the new size and time of a file after a refresh', () => withFolder('/changed/', ['a.txt', 'b.txt'], (folder, refresh) => {
    const [link, {time}] = [row('a.txt'), {time: textOf('a.txt', 'date')}];
    assert.equal(textOf('a.txt', 'size'), '1 B');
    assert.equal(refresh(), '', 'nothing changed');

    get('/changed/a.txt', {size: 9, time: 1e12});
    assert.equal(refresh(), 'a.txt');
    assert.equal(textOf('a.txt', 'size'), '9 B');
    assert.notEqual(textOf('a.txt', 'date'), time);
    assert.equal(row('a.txt').querySelector('.size').getAttribute('data-bytes'), '9');
    assert.equal(row('a.txt'), link, 'in the same row');
    assert.equal(refresh(), '');
}));

test('view does not show an item twice that it has already', () => withFolder('/found/', ['a'], (folder, refresh) => {
    get('/found/b'); // by a search
    view.setLocation(folder);
    refresh();
    assert.equal(labels(), 'a,b');
    get('/found/c'); // by the tree, the view does not know it
    refresh();
    refresh();
    assert.equal(labels(), 'a,b,c');
    Item.remove('/found/a');
    refresh();
    assert.equal(labels(), 'b,c');
}));

test('view makes a new row for a folder that got a page of its own', () => withFolder('/kind/', ['a.txt'], (folder, refresh) => {
    const sub = {size: null, managed: true, fetched: false};
    get('/kind/sub/', sub);
    get('/kind/zoo/', sub);
    refresh();
    const [changedRow, otherRow] = [row('sub'), row('zoo')];
    const isPage = () => row('sub').classList.contains('page');
    assert.ok(!isPage());
    changedRow.querySelector('a').focus();
    get('/kind/sub/', {...sub, managed: false});
    refresh();
    assert.equal(labels(), 'a.txt,sub,zoo');
    assert.ok(isPage() && row('sub') !== changedRow && row('zoo') === otherRow);
    assert.ok(row('sub').querySelector('.icon img').src.includes('folder-page'));
    assert.equal(doc.activeElement, row('sub').querySelector('a'), 'the focus stays in the row');
    get('/kind/sub/', sub);
    refresh();
    assert.ok(!isPage());
    assert.equal(labels(), 'a.txt,sub,zoo');
}));

test('view updates the rows of a filter', () => withFolder('/part/', ['a.jpg', 'b.png'], folder => {
    const filtered = () => Object.values(folder.content).filter(item => item.label.endsWith('.jpg'));
    const refresh = () => view.updateItems(folder, filtered(), 'noMatch');
    view.setHint('noMatch');
    view.setItems(filtered());
    const link = row('a.jpg');
    event.pub('location.refreshed', folder);
    assert.equal(labels(), 'a.jpg', 'not the whole folder');
    get('/part/c.jpg');
    get('/part/d.png');
    get('/part/a.jpg', {size: 7});
    refresh();
    assert.deepEqual([labels(), textOf('a.jpg', 'size'), row('a.jpg')], ['a.jpg,c.jpg', '7 B', link]);
    Item.remove('/part/a.jpg');
    Item.remove('/part/c.jpg');
    refresh();
    assert.deepEqual([labels(), shown('view-hint')], ['', 'l10n-noMatch']);
    event.pub('location.refreshed', folder);
    assert.equal(labels(), '', 'it is still a filter');
}));

test('view tells when the list could not be loaded', () => withFolder('/state/', ['a'], (folder, refresh) => {
    const state = () => [labels(), shown('view-note'), shown('view-hint')];
    assert.deepEqual(state(), ['a', '', '']);
    folder.isOutdated = true;
    refresh();
    assert.deepEqual(state(), ['a', 'l10n-loadFailed', '']);
    folder.isOutdated = false;
    refresh();
    assert.deepEqual(state(), ['a', '', '']);

    Item.remove('/state/a');
    folder.isOutdated = true;
    view.setLocation(folder);
    assert.deepEqual(state(), ['', 'l10n-loadFailed', ''], 'it can have files');
    folder.isOutdated = false;
    refresh();
    assert.deepEqual(state(), ['', '', 'l10n-empty']);
    folder.isMissing = true;
    refresh();
    assert.deepEqual(state(), ['', 'l10n-folderGone', '']);
    folder.isMissing = false;
    view.setHint('noMatch');
    view.setItems([]);
    assert.deepEqual(state(), ['', '', 'l10n-noMatch']);
    view.setLocation(folder);
    assert.deepEqual(state(), ['', '', 'l10n-empty'], 'every class sets the text');
}));

// eslint-disable-next-line max-statements
test('ext.thumbnails asks for a new thumbnail when a file has changed', () => withFolder('/thumbs/', ['a.jpg', 'b.jpg'], async (folder, refresh) => {
    const {requestPatiently} = server;
    const requests = [];
    let version = 1;
    Object.values(folder.content).forEach(item => {
        item.type = 'img-jpg';
    });
    server.requestPatiently = async ({thumbs}) => {
        requests.push(thumbs.map(({href}) => href).join());
        return {thumbs: thumbs.map(({href}) => version && `${href}?${version}`)};
    };
    const img = label => row(label).querySelector('.icon.square img');
    const src = label => img(label).getAttribute('src');
    try {
        view.setLocation(folder);
        await wait();
        assert.deepEqual([src('a.jpg'), src('b.jpg')], ['/thumbs/a.jpg?1', '/thumbs/b.jpg?1']);
        refresh();
        await wait();
        assert.equal(requests.length, 1);

        version = 2;
        get('/thumbs/a.jpg', {size: 2});
        refresh();
        assert.equal(src('a.jpg'), '/thumbs/a.jpg?1', 'the old one stays until then');
        await wait();
        assert.deepEqual([src('a.jpg'), src('b.jpg')], ['/thumbs/a.jpg?2', '/thumbs/b.jpg?1']);
        assert.equal(requests[1], '/thumbs/a.jpg');

        version = 0;
        get('/thumbs/a.jpg', {size: 3});
        view.setItems([]); // changed while something else is shown
        view.setLocation(folder);
        await wait();
        assert.ok(!img('a.jpg').classList.contains('thumb'), 'there is none for this one');
        version = 4;
        get('/thumbs/b.jpg', {time: 2});
        refresh();
        version = null;
        await wait();
        assert.ok(!img('b.jpg').classList.contains('thumb'));
        assert.equal(src('b.jpg'), folder.content['/thumbs/b.jpg'].icon);
    } finally {
        server.requestPatiently = requestPatiently;
    }
}));
